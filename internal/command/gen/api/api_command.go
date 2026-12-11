package api

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/proto"
	"github.com/dxinli/kratos-kit/internal/rewrite"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// apiOptions carries the flags of `gen api`.
type apiOptions struct {
	all    bool
	protos []string
	dryRun bool
	check  bool
}

// NewCommand returns the gen api command with an injected tool runner, the
// seam the gen group and tests use to observe tool calls. The command
// generates the API layer of an application — for service apps the standard
// CRUD protos of Repos lacking one (with // repo: annotations) plus the
// annotation-driven service → usecase → Repo chains, and for every app the
// TODO skeletons of unannotated RPCs — then regenerates the API artifacts
// through buf and wire.
func NewCommand(runner tool.ToolRunner) *cobra.Command {
	var opts apiOptions
	cmd := &cobra.Command{
		Use:   "api <app> (--all | --proto <path>...)",
		Short: "Generate the API layer of an application",
		Long: `Generate the API layer of an application: the proto contract in
api/<app>/v1, the service-layer handlers, the biz usecases, the server
registration and the wire ProviderSets.

With --all, service applications first get a standard CRUD proto (Create /
Get / List / Update / Delete, each annotated "// repo: <Repo>.<Method>") for
every Repo in biz/repo.go that has no proto yet; every proto service then
gets processed. Annotated RPCs generate the service → usecase → Repo call
chain; unannotated RPCs generate a compilable TODO skeleton. Interface
applications process their hand-written protos only; CRUD protos are
service-app material.

Use --proto <path>... to process specific proto files without generating new
ones, --check to verify the installed API layer without writing (stale
compile artifacts fail), --dry-run to print the plan.`,
		Example: `  # Generate the API layer of every proto, adding CRUD protos for missing Repos
  kratos-kit gen api fulfillment --all

  # Process specific proto files only
  kratos-kit gen api fulfillment --proto api/fulfillment/v1/store.proto`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runGenAPI(cmd, args[0], opts, runner)
		},
	}
	cmd.Flags().BoolVar(&opts.all, "all", false, "generate the API layer of every proto, adding CRUD protos for Repos lacking one")
	cmd.Flags().StringSliceVar(&opts.protos, "proto", nil, "process the named proto files only (project-relative paths)")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "print what would be generated without writing")
	cmd.Flags().BoolVar(&opts.check, "check", false, "verify the installed API layer without writing; exit non-zero on drift")
	return cmd
}

// runGenAPI locates the application in the registry and runs one gen api pass.
func runGenAPI(cmd *cobra.Command, appName string, opts apiOptions, runner tool.ToolRunner) error {
	if opts.dryRun && opts.check {
		return fmt.Errorf("--dry-run and --check are mutually exclusive")
	}
	if opts.all && len(opts.protos) > 0 {
		return fmt.Errorf("--all cannot be combined with --proto")
	}
	if !opts.all && len(opts.protos) == 0 {
		return fmt.Errorf("gen api needs --all or --proto <path>...")
	}
	root, app, err := meta.LoadApp(appName)
	if err != nil {
		return err
	}
	module, err := gomod.Module(root)
	if err != nil {
		return fmt.Errorf("read module: %w", err)
	}
	return RunAPI(apiRunOptions{
		ProjectRoot: root,
		App:         *app,
		Module:      module,
		Runner:      runner,
		Stdout:      cmd.OutOrStdout(),
		Stderr:      cmd.ErrOrStderr(),
		All:         opts.all,
		Protos:      opts.protos,
		DryRun:      opts.dryRun,
		Check:       opts.check,
	})
}

// apiRunOptions carries one gen api run.
type apiRunOptions struct {
	ProjectRoot string
	App         meta.App
	Module      string
	Runner      tool.ToolRunner
	Stdout      io.Writer
	Stderr      io.Writer

	All    bool
	Protos []string
	DryRun bool
	Check  bool
}

// RunAPI executes one gen api run: scan biz/repo.go and the app's protos,
// generate the missing CRUD protos (service apps, --all), render every
// service's chain or skeleton, patch the registration and ProviderSets, then
// regenerate the API artifacts through buf and wire. Failures roll back.
func RunAPI(opts apiRunOptions) error {
	if opts.Runner == nil {
		return fmt.Errorf("tool runner is unavailable")
	}
	r := &apiRun{
		opts:      opts,
		root:      opts.ProjectRoot,
		appDir:    appDirOf(opts.App),
		protosDir: protoDirOf(opts.App),
	}
	if err := r.plan(); err != nil {
		return err
	}
	if len(r.changes) == 0 && !opts.Check {
		fmt.Fprintf(opts.Stdout, "gen api %s: nothing to generate (API layer already installed)\n", opts.App.Name)
		return nil
	}
	if opts.DryRun || opts.Check {
		return r.report()
	}
	return r.apply()
}

// appDirOf is the app directory as a project-relative slash path.
func appDirOf(app meta.App) string {
	return filepath.ToSlash(filepath.Join("app", app.Layer, app.Name))
}

// protoDirOf is the app's proto package as a project-relative slash path.
func protoDirOf(app meta.App) string {
	return filepath.ToSlash(filepath.Join("api", app.Name, "v1"))
}

// apiRun carries one gen api run: the planned changes and the rollback
// snapshot taken before anything is written.
type apiRun struct {
	opts apiRunOptions
	root string
	// appDir and protosDir are project-relative slash paths.
	appDir    string
	protosDir string

	// repos holds the Repos parsed from biz/repo.go, for annotation targets.
	repos []apiRepoInterface
	// planned holds one plan per processed proto service, sorted by name.
	planned []apiServicePlan
	// changes holds the materialized file writes in order.
	changes []rewrite.Change
	// touched maps each file this run plans to write to its planned content,
	// so a duplicate change is dropped (idempotency).
	touched map[string]string
	// snapshot maps each file this run writes to its pre-run content (empty
	// when the file did not exist), deciding the change's Create flag.
	snapshot map[string]string
}

// apiServicePlan is one proto service's generation: its RPCs with their
// annotations and the parsed messages the service layer converts.
type apiServicePlan struct {
	// Service is the protobuf service name, e.g. StoreService.
	Service string
	// Base is the service base name, e.g. Store.
	Base string
	// AppName, AppLayer and Module locate the app for import rendering.
	AppName  string
	AppLayer string
	Module   string
	// ProtoFile is the project-relative proto file the service was read from.
	ProtoFile string
	// Generated reports whether kit generated this proto file this run.
	Generated bool
	// RepoName is the Repo port this service is annotated to, "" when none.
	RepoName string
	// Messages maps every message name of the proto file to its fields.
	Messages map[string][]proto.Field
	RPCs     []apiRPCPlan
}

// apiRPCPlan is one RPC's generation shape.
type apiRPCPlan struct {
	Name     string // GetStore
	Request  string // GetStoreRequest
	Response string // GetStoreResponse
	// Annotation is the "// repo: <Repo>.<Method>" target, "" when absent.
	Annotation string
}

// plan scans the app's repos and protos, generates the missing CRUD protos
// (service apps, --all), and materializes the chain/skeleton changes.
func (r *apiRun) plan() error {
	repos, err := r.scanRepos()
	if err != nil {
		return err
	}
	r.repos = repos

	files, err := apiProtoFiles(r.root, r.protosDir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no proto files under %s; the app has no API contract yet", r.protosDir)
	}

	// Generated CRUD protos are scanned from their content: written to disk
	// for real runs, kept in memory for --dry-run / --check plans.
	generated := map[string]apiServicePlan{}
	selected := files
	if len(r.opts.Protos) > 0 {
		selected, err = selectAPIProtos(r.protosDir, r.opts.Protos)
		if err != nil {
			return err
		}
	} else if r.opts.All && r.opts.App.Layer == "service" {
		// --all on a service app: every Repo without a proto gets the
		// standard CRUD proto. Interface apps process hand-written protos
		// only.
		if err := r.planCrudProtos(repos); err != nil {
			return err
		}
		for _, change := range crudProtoChanges(r.changes) {
			content := change.Content
			if rewrite.FileExists(r.root, change.Path) {
				data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(change.Path)))
				if err != nil {
					return fmt.Errorf("read %s: %w", change.Path, err)
				}
				content = string(data)
			}
			filePlans, err := scanAPIServices(content, r.opts.App, r.opts.Module, repos)
			if err != nil {
				return err
			}
			for _, plan := range filePlans {
				if _, dup := generated[plan.Service]; dup {
					return fmt.Errorf("service %q is declared in more than one proto file", plan.Service)
				}
				generated[plan.Service] = plan
			}
		}
	}

	plans := map[string]apiServicePlan{}
	for _, file := range selected {
		data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(file)))
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}
		filePlans, err := scanAPIServices(string(data), r.opts.App, r.opts.Module, repos)
		if err != nil {
			return err
		}
		for _, plan := range filePlans {
			if _, dup := plans[plan.Service]; dup {
				return fmt.Errorf("service %q is declared in more than one proto file", plan.Service)
			}
			plans[plan.Service] = plan
		}
	}
	for service, plan := range generated {
		if _, dup := plans[service]; dup {
			return fmt.Errorf("service %q is declared in more than one proto file", plan.Service)
		}
		plans[service] = plan
	}

	names := make([]string, 0, len(plans))
	for name := range plans {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		plan := plans[name]
		r.planned = append(r.planned, plan)
		if err := r.planService(plan); err != nil {
			return err
		}
	}
	rewrite.SortChanges(r.changes)
	return nil
}

// scanRepos parses biz/repo.go for the Repo interfaces and their entity
// structs: the file-level ownership of gen data, read-only here. A service app
// needs it (CRUD protos come from its Repos); an interface app may not have
// one, because its protos are hand-written and it has no table Repos.
func (r *apiRun) scanRepos() ([]apiRepoInterface, error) {
	repoPath := filepath.ToSlash(filepath.Join(r.appDir, "internal", "biz", "repo.go"))
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(repoPath)))
	if err != nil {
		if os.IsNotExist(err) {
			if r.opts.App.Layer == "interface" {
				return nil, nil
			}
			return nil, fmt.Errorf("%s is missing; gen data populates biz/repo.go first", repoPath)
		}
		return nil, fmt.Errorf("read %s: %w", repoPath, err)
	}
	repos, err := scanRepoInterfaces(string(data))
	if err != nil {
		return nil, err
	}
	if len(repos) == 0 && r.opts.App.Layer != "interface" {
		return nil, fmt.Errorf("%s declares no Repo interface; gen data populates biz/repo.go first", repoPath)
	}
	return repos, nil
}

// planCrudProtos generates the standard CRUD proto of every Repo that has
// no proto file yet: entity message from the biz struct, the five CRUD
// RPCs each annotated to the Repo method of the same verb. The generated
// file stays a planned change; plan() scans its content from memory, so a
// dry-run / check never writes and a failed apply removes it with the rest of
// the run's created files.
func (r *apiRun) planCrudProtos(repos []apiRepoInterface) error {
	for _, repo := range repos {
		if repo.Entity == "" || repo.EntityFields == nil {
			continue
		}
		path := crudProtoFileOf(r.opts.App.Name, repo.Entity)
		if rewrite.FileExists(r.root, path) || changeOf(r.changes, path) != nil {
			continue
		}
		content, err := renderCrudProto(r.opts.App.Name, r.opts.Module, repo)
		if err != nil {
			return err
		}
		r.changes = append(r.changes, rewrite.Change{
			Path:    path,
			Content: content,
			Create:  true,
			Kind:    "crud proto",
		})
	}
	return nil
}

// crudProtoFileOf derives the proto file name of one entity: store.proto.
func crudProtoFileOf(appName, entity string) string {
	return filepath.ToSlash(filepath.Join("api", appName, "v1", naming.LowerFirst(entity)+".proto"))
}

// crudProtoChanges lists the generated CRUD proto changes of one run.
func crudProtoChanges(changes []rewrite.Change) []rewrite.Change {
	var selected []rewrite.Change
	for _, change := range changes {
		if change.Kind == "crud proto" {
			selected = append(selected, change)
		}
	}
	return selected
}

// changeOf finds one change by path.
func changeOf(changes []rewrite.Change, path string) *rewrite.Change {
	for i := range changes {
		if changes[i].Path == path {
			return &changes[i]
		}
	}
	return nil
}

// planService materializes one service's chain or skeleton: the biz usecase
// file, the service file, the registration patch and both ProviderSets.
// Files that already exist are appended to method-by-method (append-only:
// hand-written and already-generated methods survive); missing files are
// rendered whole.
func (r *apiRun) planService(s apiServicePlan) error {
	repo := apiRepoByName(r.repos, s.RepoName)
	bizPath := filepath.ToSlash(filepath.Join(r.appDir, "internal", "biz", naming.LowerFirst(s.Base)+".go"))
	servicePath := filepath.ToSlash(filepath.Join(r.appDir, "internal", "service", naming.LowerFirst(s.Base)+".go"))

	var bizContent, serviceContent string
	if repo != nil {
		bizBlocks := renderBizUsecaseMethods(s, *repo)
		serviceBlocks, err := renderServiceMethods(s, *repo)
		if err != nil {
			return err
		}
		if rewrite.FileExists(r.root, bizPath) {
			bizContent, err = appendMethodBlocks(string(mustReadFile(r.root, bizPath)), "uc", bizBlocks)
			if err != nil {
				return fmt.Errorf("append %s: %w", bizPath, err)
			}
		} else {
			bizContent = renderBizUsecaseHeader(s, *repo) + joinMethodBlocks(bizBlocks)
		}
		if rewrite.FileExists(r.root, servicePath) {
			serviceContent, err = appendMethodBlocks(string(mustReadFile(r.root, servicePath)), "s", serviceBlocks)
			if err != nil {
				return fmt.Errorf("append %s: %w", servicePath, err)
			}
		} else {
			serviceContent = renderServiceHeader(s, *repo) + joinMethodBlocks(serviceBlocks)
		}
	} else if !rewrite.FileExists(r.root, bizPath) {
		bizContent = mustRenderSkeletonBiz(s)
	}
	if !rewrite.FileExists(r.root, servicePath) && serviceContent == "" {
		serviceContent = mustRenderSkeletonService(s)
	}

	if bizContent != "" {
		r.addChange(bizPath, bizContent, "biz usecase")
	}
	if serviceContent != "" {
		r.addChange(servicePath, serviceContent, "service")
	}
	return r.planRegistrations(s)
}

// mustReadFile reads one project-relative file; a missing file is fatal here
// because every caller checked existence first.
func mustReadFile(root, path string) []byte {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return nil
	}
	return data
}

// appendMethodBlocks appends the missing method blocks of one file: blocks
// whose method name is not declared yet are appended at EOF, keeping the
// file's existing content byte-identical.
func appendMethodBlocks(content, kind string, blocks []string) (string, error) {
	if len(blocks) == 0 {
		return content, nil
	}
	present := map[string]bool{}
	for _, match := range methodDeclRe.FindAllStringSubmatch(content, -1) {
		present[match[2]] = true
	}
	for _, match := range plainFuncRe.FindAllStringSubmatch(content, -1) {
		present[match[1]] = true
	}
	var b strings.Builder
	b.WriteString(content)
	if !strings.HasSuffix(b.String(), "\n") {
		b.WriteString("\n")
	}
	for _, block := range blocks {
		name := methodBlockName(block)
		if present[name] {
			continue
		}
		b.WriteString("\n")
		b.WriteString(block)
		b.WriteString("\n")
	}
	return b.String(), nil
}

// methodDeclRe matches one method declaration's receiver and name: "uc" or
// "s" receivers, e.g. "func (uc *StoreUsecase) GetStore".
var methodDeclRe = regexp.MustCompile(`(?m)^\s*func \((uc|s) \*\w+\) (\w+)\(`)

// plainFuncRe matches one plain function declaration's name, e.g. the entity
// converters "func storeToProto(m *biz.Store) *v1.Store".
var plainFuncRe = regexp.MustCompile(`(?m)^\s*func (\w+)\(`)

// methodBlockName extracts one block's declaration name: methods keep their
// method name, plain functions (the entity converters) theirs.
func methodBlockName(block string) string {
	if match := methodDeclRe.FindStringSubmatch(block); match != nil {
		return match[2]
	}
	if match := plainFuncRe.FindStringSubmatch(block); match != nil {
		return match[1]
	}
	return ""
}

// joinMethodBlocks joins rendered method blocks with blank lines.
func joinMethodBlocks(blocks []string) string {
	return strings.Join(blocks, "\n\n")
}

// mustRenderSkeletonBiz renders the skeleton biz file; errors are fatal in
// plan context because their inputs are already scanned.
func mustRenderSkeletonBiz(s apiServicePlan) string {
	content, err := renderBizSkeleton(s)
	if err != nil {
		return ""
	}
	return content
}

// mustRenderSkeletonService renders the skeleton service file.
func mustRenderSkeletonService(s apiServicePlan) string {
	content, err := renderServiceSkeleton(s)
	if err != nil {
		return ""
	}
	return content
}

// apiRepoByName resolves one Repo name against the parsed repos.
func apiRepoByName(repos []apiRepoInterface, name string) *apiRepoInterface {
	if name == "" {
		return nil
	}
	for i := range repos {
		if repos[i].Name == name {
			return &repos[i]
		}
	}
	return nil
}

// planRegistrations patches the layer's server file and both ProviderSets
// for one service: the Register call and constructor parameter on the server,
// the usecase and service constructors on the ProviderSets. Existing entries
// survive.
func (r *apiRun) planRegistrations(s apiServicePlan) error {
	ucEntry := "New" + s.Base + "Usecase"
	svcEntry := "New" + s.Service

	// biz/biz.go and service/service.go: append one constructor each.
	for _, pair := range []struct{ path, entry, kind string }{
		{filepath.ToSlash(filepath.Join(r.appDir, "internal", "biz", "biz.go")), ucEntry, "biz providers"},
		{filepath.ToSlash(filepath.Join(r.appDir, "internal", "service", "service.go")), svcEntry, "service providers"},
	} {
		data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(pair.path)))
		if err != nil {
			return fmt.Errorf("read %s: %w", pair.path, err)
		}
		patched, err := appendProviderSet(string(data), pair.entry)
		if err != nil {
			return fmt.Errorf("patch %s: %w", pair.path, err)
		}
		r.addChange(pair.path, patched, pair.kind)
	}

	// server/<layer>.go: the registration line and the constructor parameter.
	var serverFile string
	switch r.opts.App.Layer {
	case "service":
		serverFile = filepath.ToSlash(filepath.Join(r.appDir, "internal", "server", "grpc.go"))
	case "interface":
		serverFile = filepath.ToSlash(filepath.Join(r.appDir, "internal", "server", "http.go"))
	}
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(serverFile)))
	if err != nil {
		return fmt.Errorf("read %s: %w", serverFile, err)
	}
	patched, err := appendServerRegistration(string(data), s, rpcVar(s))
	if err != nil {
		return fmt.Errorf("patch %s: %w", serverFile, err)
	}
	if patched != string(data) {
		r.addChange(serverFile, patched, "server registration")
	}
	return nil
}

// rpcVar derives the service-layer variable name from a service plan:
// StoreService -> storeSvc.
func rpcVar(s apiServicePlan) string {
	return naming.LowerFirst(s.Base) + "Svc"
}

// appendServerRegistration inserts the Register call of one service into
// the layer's server constructor, after the placeholder registration, and
// adds the constructor parameter. Repeated services are skipped by the
// caller.
func appendServerRegistration(content string, s apiServicePlan, varName string) (string, error) {
	layer := "grpc"
	if strings.Contains(content, "NewHTTPServer") {
		layer = "http"
	}
	suffix := "Server"
	if layer == "http" {
		suffix = "HTTPServer"
	}
	register := "v1.Register" + s.Service + suffix + "(srv, " + varName + ")"
	// Already registered under any receiver variable (re-runs, or a
	// hand-written service sharing the placeholder's name): the call and
	// its parameter stay as they are.
	regPrefix := "v1.Register" + s.Service + suffix + "(srv, "
	if strings.Contains(content, regPrefix) {
		return content, nil
	}

	// 1. The constructor parameter: before the closing paren of the
	// signature, so existing parameters keep their order.
	sig := "func New" + layerName(layer) + "Server("
	sigIdx := strings.Index(content, sig)
	if sigIdx < 0 {
		return "", fmt.Errorf("server constructor %s is absent", sig)
	}
	depth, closeIdx := 0, -1
	for i := sigIdx + len(sig) - 1; i < len(content); i++ {
		switch content[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				closeIdx = i
				break
			}
		}
		if closeIdx >= 0 {
			break
		}
	}
	if closeIdx < 0 {
		return "", fmt.Errorf("server constructor signature does not close")
	}
	param := ", " + varName + " *service." + s.Service
	withParam := content[:closeIdx] + param + content[closeIdx:]

	// 2. The registration line: inserted as its own line after the
	// placeholder's registration.
	anchor := "Server(srv, "
	anchorIdx := strings.Index(withParam, anchor)
	if anchorIdx < 0 {
		return "", fmt.Errorf("placeholder registration is absent from the server file")
	}
	lineEnd := anchorIdx + len(anchor)
	for lineEnd < len(withParam) && withParam[lineEnd] != '\n' {
		lineEnd++
	}
	if lineEnd < len(withParam) {
		lineEnd++ // include the newline
	}
	return withParam[:lineEnd] + "\t" + register + "\n" + withParam[lineEnd:], nil
}

// layerName maps a transport to its constructor name: grpc -> GRPC, http -> HTTP.
func layerName(layer string) string {
	if layer == "http" {
		return "HTTP"
	}
	return "GRPC"
}

// placeholderService derives the placeholder service name of a server file
// from its existing registration call: "v1.RegisterFulfillmentServer(srv,
// svc)" -> Fulfillment.
func placeholderService(content string) string {
	idx := strings.Index(content, "Server(srv, svc)")
	if idx < 0 {
		return ""
	}
	head := content[:idx]
	reg := strings.LastIndex(head, "v1.Register")
	if reg < 0 {
		return ""
	}
	return strings.TrimPrefix(head[reg:], "v1.Register")
}

// appendProviderSet appends one constructor to the wire.NewSet call of one
// ProviderSet declaration, keeping existing entries and sorting them.
func appendProviderSet(content, entry string) (string, error) {
	idx := strings.Index(content, "var ProviderSet = wire.NewSet(")
	if idx < 0 {
		return "", fmt.Errorf("no wire.NewSet ProviderSet declaration")
	}
	depth, end := 0, -1
	for i := idx; i < len(content); i++ {
		switch content[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}
	}
	if end < 0 {
		return "", fmt.Errorf("wire.NewSet declaration does not close")
	}
	call := content[idx : end+1]
	if strings.Contains(call, entry) {
		return content, nil
	}
	entries := strings.TrimSuffix(strings.TrimPrefix(call, "var ProviderSet = wire.NewSet("), ")")
	parts := rewrite.SplitTopLevelArgs(entries)
	parts = append(parts, entry)
	sort.Strings(parts)
	patched := "var ProviderSet = wire.NewSet(" + strings.Join(parts, ", ") + ")"
	return content[:idx] + patched + content[end+1:], nil
}

// report prints the plan for --dry-run and the installed state for --check.
func (r *apiRun) report() error {
	if r.opts.Check {
		return r.check()
	}
	fmt.Fprintf(r.opts.Stdout, "gen api %s: plan:\n", r.opts.App.Name)
	for _, c := range r.changes {
		fmt.Fprintf(r.opts.Stdout, "  %s: %s\n", c.Kind, c.Path)
	}
	return nil
}

// check verifies the installed state without writing: every planned change's
// file must exist, the conf.pb.go artifact must match its proto (regenerated
// in a temp dir), and the tree the last run wrote must be in place.
func (r *apiRun) check() error {
	drifted := false
	for _, c := range r.changes {
		full := filepath.Join(r.root, filepath.FromSlash(c.Path))
		if _, err := os.Stat(full); err != nil {
			fmt.Fprintf(r.opts.Stdout, "drift: %s is missing\n", c.Path)
			drifted = true
		}
	}
	if stale, err := tool.StaleConf(tool.Request{
		ProjectRoot: r.root,
		AppDir:      r.appDir,
		ConfPath:    filepath.ToSlash(filepath.Join(r.appDir, "internal", "conf")),
	}, r.opts.Runner); err != nil {
		fmt.Fprintf(r.opts.Stdout, "drift: %v\n", err)
		drifted = true
	} else if stale {
		fmt.Fprintf(r.opts.Stdout, "drift: internal/conf/conf.pb.go is stale; run gen api to regenerate it\n")
		drifted = true
	}
	if drifted {
		return fmt.Errorf("gen api %s: drift detected; run gen api to regenerate", r.opts.App.Name)
	}
	fmt.Fprintf(r.opts.Stdout, "gen api %s: api layer passed\n", r.opts.App.Name)
	return nil
}

// apply writes the planned files and regenerates the compile artifacts in the
// documented order: preflight, api (buf), wire, tidy, build. Any failure
// rolls the whole run back.
func (r *apiRun) apply() error {
	// The app directory and the API proto directory are the rollback
	// authority: tools (buf, wire) rewrite files no change entry tracks
	// (wire_gen.go, *.pb.go), so the pre-run tree is what a failure restores.
	dirs := []string{r.appDir, r.protosDir}
	preContents := snapshotDirs(r.root, dirs)
	fail := func(err error) error {
		restoreDirs(r.root, dirs, preContents)
		return err
	}

	r.touched = map[string]string{}
	for _, change := range r.changes {
		if change.Content == "" {
			continue
		}
		path := filepath.Join(r.root, filepath.FromSlash(change.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fail(fmt.Errorf("create directory for %s: %w", change.Path, err))
		}
		if string(preContents[change.Path]) == change.Content {
			continue // byte-identical: hand-edited or already generated
		}
		if err := os.WriteFile(path, []byte(change.Content), 0o644); err != nil {
			return fail(fmt.Errorf("write %s: %w", change.Path, err))
		}
	}

	req := tool.Request{
		ProjectRoot: r.root,
		AppDir:      r.appDir,
		ConfPath:    filepath.Join(r.appDir, "internal", "conf"),
		APIPath:     r.protosDir,
	}
	if err := r.opts.Runner.Preflight(req); err != nil {
		return fail(err)
	}
	if err := r.opts.Runner.GenerateAPI(req); err != nil {
		return fail(err)
	}
	if err := r.opts.Runner.GenerateWire(req); err != nil {
		return fail(err)
	}
	if err := r.opts.Runner.Tidy(req); err != nil {
		return fail(err)
	}
	if err := r.opts.Runner.Build(req); err != nil {
		return fail(err)
	}
	fmt.Fprintf(r.opts.Stdout, "gen api %s: generated %d service(s)\n", r.opts.App.Name, len(r.planned))
	for _, c := range r.changes {
		fmt.Fprintf(r.opts.Stdout, "  %s: %s\n", c.Kind, c.Path)
	}
	return nil
}

// snapshotDirs records every file under dirs with its content, keyed by
// project-relative slash path. It is the rollback authority for the files a
// run writes directly plus the artifacts buf and wire rewrite.
func snapshotDirs(root string, dirs []string) map[string][]byte {
	snapshot := map[string][]byte{}
	for _, dir := range dirs {
		_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
			if data, err := os.ReadFile(path); err == nil {
				snapshot[rel] = data
			}
			return nil
		})
	}
	return snapshot
}

// restoreDirs rewrites every snapshotted file, removes files created since
// the snapshot, and prunes the directories the run emptied.
func restoreDirs(root string, dirs []string, snapshot map[string][]byte) {
	for rel, data := range snapshot {
		_ = os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), data, 0o644)
	}
	for _, dir := range dirs {
		full := filepath.Join(root, filepath.FromSlash(dir))
		_ = filepath.WalkDir(full, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
			if _, ok := snapshot[rel]; !ok {
				_ = os.Remove(path)
			}
			return nil
		})
		pruneEmptyDirs(full)
	}
}

// pruneEmptyDirs removes directories below dir that are now empty.
func pruneEmptyDirs(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return nil
		}
		dirs = append(dirs, path)
		return nil
	})
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, path := range dirs {
		if entries, err := os.ReadDir(path); err == nil && len(entries) == 0 {
			_ = os.Remove(path)
		}
	}
}

// addChange records one planned write; a byte-identical content means the
// file is unchanged and the change is dropped (idempotency).
func (r *apiRun) addChange(path, content, kind string) {
	if r.touched == nil {
		r.touched = map[string]string{}
	}
	if r.touched[path] == content {
		return
	}
	if r.snapshot == nil {
		r.snapshot = map[string]string{}
	}
	if _, ok := r.snapshot[path]; !ok {
		if data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(path))); err == nil {
			r.snapshot[path] = string(data)
		} else {
			r.snapshot[path] = ""
		}
	}
	r.changes = append(r.changes, rewrite.Change{Path: path, Content: content, Create: r.snapshot[path] == "", Kind: kind})
	r.touched[path] = content
}

// selectAPIProtos resolves the --proto list against the app's proto package:
// every path must be an existing project-relative proto file under api/<app>/v1.
func selectAPIProtos(protosDir string, paths []string) ([]string, error) {
	selected := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, raw := range paths {
		rel := filepath.ToSlash(filepath.Clean(raw))
		if !strings.HasPrefix(rel, "api/") || !strings.HasSuffix(rel, ".proto") {
			return nil, fmt.Errorf("--proto %q must be a project-relative proto path under api/", raw)
		}
		if !strings.HasPrefix(rel, protosDir+"/") {
			return nil, fmt.Errorf("--proto %q is not under %s", raw, protosDir)
		}
		if _, err := os.Stat(filepath.FromSlash(rel)); err != nil {
			return nil, fmt.Errorf("--proto %q does not exist", raw)
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		selected = append(selected, rel)
	}
	sort.Strings(selected)
	if len(selected) == 0 {
		return nil, fmt.Errorf("gen api needs --all or --proto <path>...")
	}
	return selected, nil
}

// apiProtoFiles lists the app's proto files, project-relative and sorted.
func apiProtoFiles(root, protosDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(protosDir)))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", protosDir, err)
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".proto") {
			continue
		}
		files = append(files, filepath.ToSlash(filepath.Join(protosDir, entry.Name())))
	}
	return files, nil
}

// apiRepoInterface is one Repo port plus the entity struct parsed from
// biz/repo.go; see api_repo.go for the scanner.

// scanAPIServices scans one proto file's content for its service
// declarations with their RPCs and // repo: annotations, validating
// annotation targets against the parsed Repos and collecting the messages
// the service layer converts.
func scanAPIServices(content string, app meta.App, module string, repos []apiRepoInterface) ([]apiServicePlan, error) {
	messages := map[string][]proto.Field{}
	if err := scanFileMessagesContent(content, messages); err != nil {
		return nil, err
	}
	var plans []apiServicePlan
	var (
		inService bool
		service   apiServicePlan
		repoName  string
		pending   []string // comment lines above the current rpc
	)
	appName := app.Name
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "// repo:"):
			pending = append(pending, strings.TrimSpace(strings.TrimPrefix(line, "// repo:")))
			continue
		case strings.HasPrefix(line, "service "):
			name := strings.TrimSuffix(strings.TrimPrefix(line, "service "), "{")
			inService = true
			service = apiServicePlan{
				Service:  strings.TrimSpace(name),
				AppName:  appName,
				AppLayer: app.Layer,
				Module:   module,
				Messages: messages,
			}
			pending = nil
			continue
		case inService && strings.HasPrefix(line, "rpc "):
			rpc, ok := proto.ParseRPC(line)
			if !ok {
				continue
			}
			plan := apiRPCPlan{Name: rpc.Name, Request: rpc.Request, Response: rpc.Response}
			if len(pending) > 0 {
				plan.Annotation = pending[len(pending)-1]
			}
			if plan.Annotation != "" {
				if _, ok := repoMethod(repos, plan.Annotation); !ok {
					return nil, fmt.Errorf("annotation target %s not found in biz/repo.go (rpc %s)", plan.Annotation, plan.Name)
				}
				if repoName == "" {
					repoName = strings.SplitN(plan.Annotation, ".", 2)[0]
				}
			}
			service.RepoName = repoName
			service.RPCs = append(service.RPCs, plan)
			pending = nil
			continue
		case inService && line == "}":
			service.Base = strings.TrimSuffix(service.Service, "Service")
			plans = append(plans, service)
			inService = false
			continue
		case line != "" && !strings.HasPrefix(line, "//"):
			pending = nil
		}
	}
	return plans, nil
}

// scanFileMessagesContent collects every message of one proto file's
// content into a map.
func scanFileMessagesContent(content string, into map[string][]proto.Field) error {
	return proto.ScanFileContent(content, func(kind, name string, fields []proto.Field, rpc proto.RPC) {
		if kind == "message" {
			into[name] = fields
		}
	})
}

// repoMethod resolves one "Repo.Method" annotation against the parsed repos.
func repoMethod(repos []apiRepoInterface, target string) (apiRepoMethod, bool) {
	parts := strings.Split(target, ".")
	if len(parts) != 2 {
		return apiRepoMethod{}, false
	}
	for _, repo := range repos {
		if repo.Name != parts[0] {
			continue
		}
		for _, method := range repo.Methods {
			if method.Name == parts[1] {
				return method, true
			}
		}
	}
	return apiRepoMethod{}, false
}
