package gen

import (
	"fmt"
	"github.com/dxinli/kratos-kit/internal/naming"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// Options carries one `gen data` run.
type Options struct {
	ProjectRoot string
	App         meta.App
	// All selects every table; Tables selects explicit ones (mutually
	// exclusive, validated by the command).
	All     bool
	Tables  []string
	Catalog component.Catalog
	Runner  tool.ToolRunner
	Stdout  io.Writer
	Stderr  io.Writer

	DryRun bool
	Check  bool
}

// Run executes one gen data table-mode run: it reads the app's migrations,
// generates the sqlc queries, regenerates sqlc code through the tool runner,
// generates the Repo implementation and the biz port, appends the wire
// providers, then re-runs wire. Table mode never touches conf.proto /
// config.yaml.
func Run(opts Options) error {
	if opts.Catalog == nil {
		return fmt.Errorf("component catalog is unavailable")
	}
	if opts.Runner == nil {
		return fmt.Errorf("tool runner is unavailable")
	}
	if opts.All && len(opts.Tables) > 0 {
		return fmt.Errorf("--all cannot be combined with --table")
	}
	if !opts.All && len(opts.Tables) == 0 {
		return fmt.Errorf("gen data needs --all or --table <t>...")
	}
	appDir := filepath.ToSlash(filepath.Join("app", opts.App.Layer, opts.App.Name))

	if _, err := findDataGenerator(opts.Catalog, opts.App); err != nil {
		return err
	}
	if _, err := findPostgres(opts.Catalog, opts.App); err != nil {
		return err
	}

	migrationsDir := filepath.Join(opts.ProjectRoot, filepath.FromSlash(appDir), "migrations")
	tables, err := parseMigrationsTables(migrationsDir)
	if err != nil {
		return err
	}
	if err := checkPrimaryKeyConvention(tables); err != nil {
		return err
	}
	if !opts.All {
		if err := selectTables(tables, opts.Tables); err != nil {
			return err
		}
	}

	module, err := gomod.Module(opts.ProjectRoot)
	if err != nil {
		return fmt.Errorf("read module: %w", err)
	}

	r := &genRun{
		opts:    opts,
		root:    opts.ProjectRoot,
		appDir:  appDir,
		module:  module,
		touched: map[string]string{},
	}
	if r.opts.DryRun || r.opts.Check {
		if err := r.plan(tables); err != nil {
			return err
		}
		return r.report()
	}
	return r.execute(tables)
}

// findDataGenerator dispatches on the unique component the app installed
// that declares generator = "data" (v1: sqlc); zero or more than one errors.
func findDataGenerator(catalog component.Catalog, app meta.App) (component.Manifest, error) {
	var found []string
	for _, c := range app.Components {
		m, err := catalog.Manifest(c.Name)
		if err != nil {
			return component.Manifest{}, fmt.Errorf("app %q records component %q which is unknown to the component catalog", app.Name, c.Name)
		}
		if m.Generator == "data" {
			found = append(found, m.Name)
		}
	}
	if len(found) == 0 {
		return component.Manifest{}, fmt.Errorf("app %q has no data generator component; run `kratos-kit app component add %s sqlc` first", app.Name, app.Name)
	}
	if len(found) > 1 {
		return component.Manifest{}, fmt.Errorf("app %q has multiple data generator components (%s); one is expected", app.Name, strings.Join(found, ", "))
	}
	return catalog.Manifest(found[0])
}

// findPostgres proves the generator's requires edge is installed: postgres
// is required by sqlc; gen data refuses a hand-edited registry too.
func findPostgres(catalog component.Catalog, app meta.App) (component.Manifest, error) {
	for _, c := range app.Components {
		if c.Name == "postgres" {
			return catalog.Manifest(c.Name)
		}
	}
	return component.Manifest{}, fmt.Errorf("app %q has no postgres component; run `kratos-kit app component add %s postgres` first", app.Name, app.Name)
}

// genRun carries one gen data run (table or downstream mode): the planned
// changes and the rollback snapshot taken before anything is written.
type genRun struct {
	// apiPath is the downstream API package path for downstream-mode runs,
	// empty for table mode.
	apiPath string
	module  string

	opts   Options
	root   string
	appDir string

	// planned holds one plan per generated table, sorted by table name.
	planned []tablePlan
	// changes holds the materialized file writes in order.
	changes []genChange
	// plannedContent maps each file this run plans to write to its planned
	// content, so re-planning the same content is dropped (idempotency). It
	// is not the rollback snapshot.
	plannedContent map[string]string
	// touched maps each file this run writes to its pre-run content, so a
	// failed run restores exactly what it changed.
	touched map[string]string
	// preExisting records every file under the app directory before the run,
	// so a failed run removes tool-created artifacts (sqlc models, wire_gen,
	// conf.pb.go) that no change entry tracks.
	preExisting map[string]bool
}

// tablePlan is one table's generation inputs after the migration and models
// scans are joined.
type tablePlan struct {
	td          tableNameData
	pk          string
	pkType      string
	pkDBDefault bool
	cols        []modelColumn
}

// plan materializes the changes of every selected table: the queries file
// (created when absent), the data implementation (created only when absent —
// an existing file is never overwritten), the biz port, and the providers
// seam. Idempotency is structural: files that already carry their generated
// content produce no change at all.
func (r *genRun) plan(tables []table) error {
	return r.planTables(tables, "all")
}

// planTables materializes one phase of the changes of every selected table:
// "queries" writes only the sqlc query files, "all" (dry-run / check) plans
// everything from the models or migrations as available. The apply phase
// after sqlc regeneration re-plans with "rest" so the data implementation
// targets the freshly generated models instead of the migration-derived
// fallback types.
func (r *genRun) planTables(tables []table, phase string) error {
	models, _ := r.loadModels()
	byName := make(map[string]modelTable, len(models))
	for _, m := range models {
		byName[m.Name] = m
	}

	bizPath := filepath.ToSlash(filepath.Join(r.appDir, "internal", "biz", "repo.go"))
	bizContent := string(r.readFileOrZero(bizPath))
	dataGoPath := filepath.ToSlash(filepath.Join(r.appDir, "internal", "data", "data.go"))
	dataGoContent := string(r.readFileOrZero(dataGoPath))

	for _, t := range tables {
		if !r.tableSelected(t.Name) {
			continue
		}
		var cols []modelColumn
		var pkType string
		if model, ok := byName[t.Name]; ok {
			cols = model.Columns
			pkType = modelTypeFor(model, t.Primary)
		} else {
			cols, pkType = migrationColumns(t)
		}
		p := tablePlan{
			td:          newTableNameData(t.Name),
			pk:          t.Primary,
			pkType:      pkType,
			pkDBDefault: isDBDefaultPk(pkType),
			cols:        cols,
		}
		var err error
		if phase == "queries" || phase == "all" {
			if err = r.planQueries(p); err != nil {
				return err
			}
		}
		if phase == "rest" || phase == "all" {
			bizContent, err = r.planTable(p, bizContent)
			if err != nil {
				return err
			}
			dataGoContent, err = r.appendProviders(dataGoContent, p)
			if err != nil {
				return err
			}
		}
		r.planned = append(r.planned, p)
	}
	if phase == "rest" || phase == "all" {
		if bizContent != string(r.readFileOrZero(bizPath)) {
			r.addChange(bizPath, bizContent, "biz repo")
		}
		if dataGoContent != string(r.readFileOrZero(dataGoPath)) {
			r.addChange(dataGoPath, dataGoContent, "providers")
		}
	}
	sort.SliceStable(r.planned, func(i, j int) bool { return r.planned[i].td.Table < r.planned[j].td.Table })
	return nil
}

// tableSelected reports whether a parsed table is in the requested set.
func (r *genRun) tableSelected(name string) bool {
	if r.opts.All {
		return true
	}
	for _, want := range r.opts.Tables {
		if want == name {
			return true
		}
	}
	return false
}

// planQueries plans one table's sqlc query file: created when absent; an
// existing file without the table's queries is reported.
func (r *genRun) planQueries(p tablePlan) error {
	queriesPath := filepath.ToSlash(filepath.Join(r.appDir, queriesFileName(p.td)))
	if content, ok := r.readOwned(queriesPath); ok {
		if !strings.Contains(content, "name: Get"+p.td.Pascal) {
			return fmt.Errorf("%s exists without Get%s queries; regenerate or hand-edit it explicitly", queriesPath, p.td.Pascal)
		}
		return nil
	}
	content, err := renderQueries(p.td, p.cols, p.pk, p.pkDBDefault)
	if err != nil {
		return err
	}
	r.addChange(queriesPath, content, "queries")
	return nil
}

// planTable plans one table's data implementation and appends the biz port;
// existing files are skipped, so repeated runs are byte-identical and
// hand-written impls survive.
func (r *genRun) planTable(p tablePlan, bizContent string) (string, error) {
	implPath := filepath.ToSlash(filepath.Join(r.appDir, dataFileName(p.td)))
	if _, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(implPath))); err == nil {
		r.changes = append(r.changes, genChange{Path: implPath, Content: "", Create: false, Kind: "data impl (exists, skipped)"})
	} else if impl, err := renderDataImpl(r.implData(p)); err != nil {
		return bizContent, err
	} else {
		r.addChange(implPath, impl, "data impl")
	}
	return r.appendRepo(bizContent, p)
}

// implData builds the data implementation render inputs of one table.
func (r *genRun) implData(p tablePlan) dataImplData {
	module, _ := gomod.Module(r.root)
	d := dataImplData{
		Module:     module,
		AppDir:     r.appDir,
		Table:      p.td.Table,
		StructName: p.td.Pascal,
		ImplName:   lowerFirst(p.td.Pascal),
		PkArg:      naming.GoFieldName(p.pk),
		PkType:     domainType(p.pkType),
	}
	d.ImportBlock = stdImportBlock(p)
	d.PgxImport = pgxImportFor(p)
	d.ListPkField = naming.GoFieldName(p.pk)
	createArgs, createCall := renderCreate(p)
	_, updateCall := renderUpdate(p)
	d.CreateArgs = createArgs
	d.CreateCall = createCall
	d.UpdateCall = updateCall
	d.BizFields = renderBizFields(p)
	d.TokenHelpers = renderTokenHelpers(p)
	d.SqlcHelpers = renderSqlcHelpers(p)
	return d
}

// execute applies the plan unless --dry-run / --check, then regenerates the
// sqlc code and re-runs wire (and builds, proving the generated layer
// compiles).
func (r *genRun) execute(tables []table) error {
	r.preExisting = scanTree(r.root, r.appDir)
	if err := r.planTables(tables, "queries"); err != nil {
		return err
	}
	if err := r.applyAndSnapshot(); err != nil {
		return err
	}
	req := tool.Request{ProjectRoot: r.root, AppDir: r.appDir}
	if err := r.opts.Runner.GenerateSchema(req); err != nil {
		r.rollback()
		return err
	}
	// The models now exist in their sqlc-generated shapes; re-plan the
	// implementations against them so the generated code matches the
	// generated queries.
	r.changes = nil
	r.planned = nil
	if err := r.planTables(tables, "rest"); err != nil {
		r.rollback()
		return err
	}
	if err := r.applyAndSnapshot(); err != nil {
		r.rollback()
		return err
	}
	if err := r.opts.Runner.GenerateWire(req); err != nil {
		r.rollback()
		return err
	}
	if err := r.opts.Runner.Build(req); err != nil {
		r.rollback()
		return err
	}
	r.reportWritten()
	return nil
}

// addChange records one planned write; a byte-identical scenario means the
// file is unchanged and the change is dropped (idempotency).
func (r *genRun) addChange(path, content, kind string) {
	if r.plannedContent == nil {
		r.plannedContent = map[string]string{}
	}
	if r.plannedContent[path] == content {
		return
	}
	r.plannedContent[path] = content
	r.changes = append(r.changes, genChange{Path: path, Content: content, Create: kind == "queries" || kind == "data impl" || kind == "biz repo", Kind: kind})
}

// readOwned reads one owned file; ok is false when it does not exist.
func (r *genRun) readOwned(path string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(path)))
	if err != nil {
		return "", false
	}
	return string(data), true
}

// readFileOrZero reads one app file, returning "" when absent.
func (r *genRun) readFileOrZero(path string) string {
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(path)))
	if err != nil {
		return ""
	}
	return string(data)
}

// applyAndSnapshot writes the planned files, snapshotting their pre-run
// content for rollback. The snapshot spans every phase of one run (queries,
// then the implementations): a path already recorded keeps its original
// content, so a failure in the second phase still restores the tree the run
// started from.
func (r *genRun) applyAndSnapshot() error {
	if r.touched == nil {
		r.touched = map[string]string{}
	}
	for _, c := range r.changes {
		if c.Content == "" {
			continue
		}
		path := filepath.Join(r.root, filepath.FromSlash(c.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("create directory for %s: %v", c.Path, err)
		}
		data := []byte(c.Content)
		if strings.HasSuffix(c.Path, ".go") {
			formatted, err := format.Source(data)
			if err != nil {
				return fmt.Errorf("gofmt %s: %v", c.Path, err)
			}
			data = formatted
		}
		old, readErr := os.ReadFile(path)
		if readErr != nil && !os.IsNotExist(readErr) {
			return fmt.Errorf("read %s: %v", c.Path, readErr)
		}
		if readErr == nil && string(data) == string(old) {
			continue // byte-identical: nothing to write, nothing to roll back
		}
		if _, recorded := r.touched[c.Path]; !recorded {
			if readErr == nil {
				r.touched[c.Path] = string(old)
			} else {
				r.touched[c.Path] = ""
			}
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return fmt.Errorf("write %s: %v", c.Path, err)
		}
	}
	return nil
}

// rollback restores every file this run changed, deleting created files and
// the tool artifacts that did not exist before the run.
func (r *genRun) rollback() {
	for path, old := range r.touched {
		full := filepath.Join(r.root, filepath.FromSlash(path))
		if old == "" {
			_ = os.Remove(full)
			continue
		}
		_ = os.WriteFile(full, []byte(old), 0o644)
	}
	r.removeNewFiles()
}

// removeNewFiles deletes files under the app directory that did not exist
// before the run and prunes directories the run emptied. Tools write
// artifacts (sqlc models, wire_gen.go, conf.pb.go) that no touched entry
// tracks, so the pre-run tree is the authority.
func (r *genRun) removeNewFiles() {
	if r.preExisting == nil || r.appDir == "" {
		return
	}
	dir := filepath.Join(r.root, filepath.FromSlash(r.appDir))
	removed := []string{}
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, r.root+string(filepath.Separator)))
		if !r.preExisting[rel] {
			removed = append(removed, path)
		}
		return nil
	})
	sort.Sort(sort.Reverse(sort.StringSlice(removed)))
	for _, path := range removed {
		_ = os.Remove(path)
	}
	pruneEmptyDirs(dir)
}

// scanTree records every existing file under dir, keyed by project-relative
// slash path.
func scanTree(root, dir string) map[string]bool {
	existing := map[string]bool{}
	_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		existing[filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))] = true
		return nil
	})
	return existing
}

// pruneEmptyDirs removes directories below dir that are now empty.
func pruneEmptyDirs(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return nil
		}
		dirs = append(dirs, path)
		return nil
	})
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, path := range dirs {
		entries, err := os.ReadDir(path)
		if err == nil && len(entries) == 0 {
			_ = os.Remove(path)
		}
	}
}

// report prints the plan for --dry-run and the installed state for --check;
// --check exits non-zero when a table has drifted (missing impl, missing
// queries, missing sqlc models).
func (r *genRun) report() error {
	if r.opts.Check {
		return r.check()
	}
	mode := "table"
	if r.apiPath != "" {
		mode = "downstream"
	}
	fmt.Fprintf(r.opts.Stdout, "gen data %s: %s mode plan:\n", r.opts.App.Name, mode)
	for _, c := range r.changes {
		fmt.Fprintf(r.opts.Stdout, "  %s: %s\n", c.Kind, c.Path)
	}
	return nil
}

// check verifies the installed state of every planned table without
// writing: the data impl, the queries file and the sqlc models must exist.
func (r *genRun) check() error {
	drifted := false
	for _, p := range r.planned {
		for _, rel := range []string{filepath.ToSlash(filepath.Join(r.appDir, dataFileName(p.td))), filepath.ToSlash(filepath.Join(r.appDir, queriesFileName(p.td)))} {
			if _, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(rel))); err != nil {
				fmt.Fprintf(r.opts.Stdout, "drift: %s is missing\n", rel)
				drifted = true
			}
		}
		modelsPath := filepath.ToSlash(filepath.Join(r.appDir, "data", "sqlcgen", "models.go"))
		if _, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(modelsPath))); err != nil {
			fmt.Fprintf(r.opts.Stdout, "drift: %s is missing\n", modelsPath)
			drifted = true
		}
	}
	if drifted {
		return fmt.Errorf("gen data %s: drift detected; run gen data to regenerate", r.opts.App.Name)
	}
	if stale, err := tool.StaleConf(tool.Request{
		ProjectRoot: r.root,
		AppDir:      r.appDir,
		ConfPath:    filepath.ToSlash(filepath.Join(r.appDir, "internal", "conf")),
	}, r.opts.Runner); err != nil {
		fmt.Fprintf(r.opts.Stdout, "drift: %v\n", err)
		return fmt.Errorf("gen data %s: drift detected; run gen data to regenerate", r.opts.App.Name)
	} else if stale {
		fmt.Fprintf(r.opts.Stdout, "drift: internal/conf/conf.pb.go is stale; run gen data to regenerate it\n")
		return fmt.Errorf("gen data %s: drift detected; run gen data to regenerate", r.opts.App.Name)
	}
	mode := "table"
	if r.apiPath != "" {
		mode = "downstream"
	}
	fmt.Fprintf(r.opts.Stdout, "gen data %s: %s mode passed\n", r.opts.App.Name, mode)
	return nil
}

// reportWritten prints the generated files of a successful run.
func (r *genRun) reportWritten() {
	fmt.Fprintf(r.opts.Stdout, "gen data %s: generated %d table(s)\n", r.opts.App.Name, len(r.planned))
	for _, c := range r.changes {
		fmt.Fprintf(r.opts.Stdout, "  %s: %s\n", c.Kind, c.Path)
	}
}

// loadModels reads the app's sqlc models.go; a missing file means sqlc has
// never run, which is a drift the report names.
func (r *genRun) loadModels() ([]modelTable, error) {
	path := filepath.ToSlash(filepath.Join(r.appDir, "data", "sqlcgen", "models.go"))
	if _, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(path))); err != nil {
		return nil, fmt.Errorf("%s is missing; run `app component add %s sqlc` and gen data once to generate it", path, r.opts.App.Name)
	}
	return parseSqlcModels(filepath.Join(r.root, filepath.FromSlash(path)))
}

// lowerFirst lower-cases the first rune of a name.
func lowerFirst(name string) string {
	if name == "" {
		return name
	}
	r := []rune(name)
	r[0] = []rune(strings.ToLower(string(r[0])))[0]
	return string(r)
}

// apply writes the downstream changes and regenerates the compile artifacts
// in the documented order: preflight, conf, api, wire, tidy, build. Any
// failure rolls the whole run back.
func (r *genRun) apply() error {
	r.preExisting = scanTree(r.opts.ProjectRoot, r.appDir)
	snapshot := map[string]string{}
	for _, change := range r.changes {
		path := filepath.Join(r.opts.ProjectRoot, filepath.FromSlash(change.Path))
		if _, err := os.Stat(path); err == nil {
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read %s: %w", change.Path, err)
			}
			snapshot[change.Path] = string(data)
		}
	}

	// created records files the run introduces; rollback deletes them.
	created := []string{}
	fail := func(err error) error {
		for path, content := range snapshot {
			_ = os.WriteFile(filepath.Join(r.opts.ProjectRoot, filepath.FromSlash(path)), []byte(content), 0o644)
		}
		for _, path := range created {
			_ = os.Remove(filepath.Join(r.opts.ProjectRoot, filepath.FromSlash(path)))
		}
		return err
	}

	for _, change := range r.changes {
		if change.Content == "" {
			continue
		}
		path := filepath.Join(r.opts.ProjectRoot, filepath.FromSlash(change.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fail(fmt.Errorf("create directory for %s: %w", change.Path, err))
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			created = append(created, change.Path)
		}
		if err := os.WriteFile(path, []byte(change.Content), 0o644); err != nil {
			return fail(fmt.Errorf("write %s: %w", change.Path, err))
		}
	}

	appDir := filepath.Join("app", r.opts.App.Layer, r.opts.App.Name)
	req := tool.Request{
		ProjectRoot: r.opts.ProjectRoot,
		AppDir:      appDir,
		ConfPath:    filepath.Join(appDir, "internal", "conf"),
	}
	if r.apiPath != "" {
		req.APIPath = r.apiPath
	}
	if err := r.opts.Runner.Preflight(req); err != nil {
		return fail(err)
	}
	if needsConfRegeneration(r.changes) {
		if err := r.opts.Runner.GenerateConf(req); err != nil {
			return fail(err)
		}
	}
	if r.apiPath != "" {
		if err := r.opts.Runner.GenerateAPI(req); err != nil {
			return fail(err)
		}
	}
	if err := r.opts.Runner.GenerateWire(req); err != nil {
		return fail(err)
	}
	if err := r.opts.Runner.Tidy(req); err != nil {
		return fail(err)
	}
	return r.opts.Runner.Build(req)
}

// needsConfRegeneration reports whether the plan touched a proto file, so
// the conf artifacts must be regenerated before wire.
func needsConfRegeneration(changes []genChange) bool {
	for _, change := range changes {
		if strings.HasSuffix(change.Path, ".proto") && change.Content != "" {
			return true
		}
	}
	return false
}
