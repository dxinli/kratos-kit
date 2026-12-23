package new

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/apppath"
	"github.com/dxinli/kratos-kit/internal/blueprint"
	appnew "github.com/dxinli/kratos-kit/internal/command/app/new"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/component/install"
	"github.com/dxinli/kratos-kit/internal/docs"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/jsonout"
	"github.com/dxinli/kratos-kit/internal/layout"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/preset"
	"github.com/dxinli/kratos-kit/internal/snapshot"
	"github.com/dxinli/kratos-kit/internal/tool"
)

type blueprintInput struct {
	present bool
	path    string
	display string
}

type orchestration struct {
	ctx     *runContext
	opts    newOptions
	runner  tool.ToolRunner
	catalog component.Catalog
	stdout  io.Writer
	stderr  io.Writer

	bp           blueprintInput
	adrDir       string
	presetResult *preset.Result
	bpResult     *blueprint.Result
	apps         []blueprint.App
	appByName    map[string]blueprint.App
	packs        []string
	presetInfo   *blueprint.PresetInfo
	project      meta.Project
	entries      []layout.Entry
	warnings     []string
	steps        []blueprint.Step
	docsPlan     []docsAction
	skipExisting bool
	resumeHint   string
	closers      []func() error
}

func runOrchestrated(ctx *runContext, opts newOptions, runner tool.ToolRunner, catalog component.Catalog, stdout, stderr io.Writer, bp blueprintInput) error {
	orch := &orchestration{
		ctx:     ctx,
		opts:    opts,
		runner:  runner,
		catalog: catalog,
		stdout:  stdout,
		stderr:  stderr,
		bp:      bp,
	}
	adrDir, err := resolveADRDir(ctx.target, opts.adrDir)
	if err != nil {
		return &runError{Code: "invalid_input", Message: err.Error(), Err: err}
	}
	orch.adrDir = adrDir
	orch.resumeHint = buildResumeHint(ctx.dirArg, opts)
	defer func() {
		for _, closeFn := range slices.Backward(orch.closers) {
			_ = closeFn()
		}
	}()

	if err := orch.resolvePresetAndBlueprint(); err != nil {
		return err
	}
	if orch.packs == nil {
		orch.packs = []string{}
	}
	orch.appByName = make(map[string]blueprint.App, len(orch.apps))
	for _, app := range orch.apps {
		orch.appByName[app.Name] = app
	}

	project, err := buildProjectFields(ctx.target, ctx.source, ctx.name, orch.presetResult)
	if err != nil {
		return &runError{Code: "invalid_preset", Message: err.Error(), Err: err}
	}
	orch.project = project

	orch.skipExisting = opts.preset != "" || opts.presetRef != "" || bp.present
	var rec *meta.Record
	if opts.resume {
		loaded, err := validateResume(orch)
		if err != nil {
			return err
		}
		rec = loaded
	} else {
		if err := validateOrchestratedTarget(ctx.target, ctx.source.Root(), orch.skipExisting); err != nil {
			return err
		}
		entries, warnings, err := ctx.source.TrackedEntries(isExcluded)
		if err != nil {
			return err
		}
		orch.entries = entries
		orch.warnings = append(append([]string{}, warnings...), orch.warnings...)
	}

	steps, err := buildOrchestrationSteps(orch, rec)
	if err != nil {
		return err
	}
	orch.steps = steps
	orch.docsPlan = computeDocsActions(ctx.target, docs.ManagedPaths(orch.packs), ctx.source.Root(), opts.resume)

	if needsToolPreflight(orch.steps) {
		if runner == nil {
			return &runError{Code: "tool_preflight_failed", Message: "tool runner is unavailable"}
		}
		req := tool.Request{ProjectRoot: ctx.source.Root()}
		if opts.resume {
			req.ProjectRoot = ctx.target
		}
		if err := runner.Preflight(req); err != nil {
			return &runError{Code: "tool_preflight_failed", Message: fmt.Sprintf("tool preflight failed: %v", err), Err: err}
		}
	}

	if opts.dryRun {
		if opts.jsonOutput {
			return jsonout.Encode(stdout, orch.resultJSON())
		}
		orch.printHuman(stdout, stderr, true)
		return nil
	}
	if err := orch.execute(); err != nil {
		return err
	}
	if opts.jsonOutput {
		return jsonout.Encode(stdout, orch.resultJSON())
	}
	orch.printHuman(stdout, stderr, false)
	return nil
}

func (o *orchestration) resolvePresetAndBlueprint() error {
	if o.bp.present {
		res, err := blueprint.Validate(blueprint.Options{
			Path:       o.bp.path,
			Preset:     o.opts.preset,
			PresetRef:  o.opts.presetRef,
			ADRDir:     o.adrDir,
			ProjectDir: o.ctx.target,
			Catalog:    o.catalog,
		})
		if err != nil {
			return mapBlueprintFailure(err)
		}
		// The result owns any temporary git preset clones; keep it open until
		// the orchestration finishes so metadata and docs rendering can read it.
		o.closers = append(o.closers, res.Close)
		o.bpResult = res
		o.presetResult = res.Preset
		o.apps = blueprint.OrderApps(res.Apps)
		o.packs = nonNilStrings(res.Packs)
		o.warnings = append(o.warnings, res.Warnings...)
		if res.Preset != nil {
			info := res.Info()
			o.presetInfo = &info
		}
		return nil
	}
	if o.opts.preset == "" && o.opts.presetRef == "" {
		o.apps = nil
		o.packs = []string{}
		return nil
	}
	if o.opts.preset == "" {
		return &runError{Code: "invalid_preset", Message: "--preset-ref requires --preset or a git URL preset in the blueprint"}
	}
	res, err := blueprint.ResolvePreset(o.opts.preset, o.opts.presetRef, o.adrDir, o.catalog)
	if err != nil {
		return mapPresetOnlyFailure(err)
	}
	o.closers = append(o.closers, res.Close)
	o.presetResult = res.Preset
	o.apps = blueprint.OrderApps(res.Apps)
	o.packs = nonNilStrings(res.Packs)
	o.warnings = append(o.warnings, res.Warnings...)
	if res.Preset != nil {
		info := blueprint.PresetInfo{Name: res.Preset.Name, Source: res.Preset.Source}
		o.presetInfo = &info
	}
	return nil
}

func resolveADRDir(target, explicit string) (string, error) {
	if explicit == "" {
		return filepath.Join(target, "docs", "adr"), nil
	}
	if filepath.IsAbs(explicit) {
		return filepath.Clean(explicit), nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve working directory: %v", err)
	}
	return filepath.Clean(filepath.Join(cwd, explicit)), nil
}

func buildProjectFields(target string, source *layout.Source, name string, presetResult *preset.Result) (meta.Project, error) {
	project, err := layout.Record(target, source)
	if err != nil {
		return meta.Project{}, err
	}
	project.Name = name
	if presetResult == nil {
		return project, nil
	}
	switch presetResult.Source.Kind {
	case "builtin":
		project.Preset = presetResult.Source.Value
	case "path":
		rel, err := filepath.Rel(target, presetResult.Source.Value)
		if err != nil {
			return meta.Project{}, fmt.Errorf("preset path %s: %v", presetResult.Source.Value, err)
		}
		presetPath := filepath.ToSlash(rel)
		if presetPath == "default" || presetPath == "minimal" {
			presetPath = "./" + presetPath
		}
		project.Preset = presetPath
	case "git":
		project.Preset = presetResult.Source.Value
		project.PresetRef = presetResult.Source.Ref
		project.PresetCommit = presetResult.Source.Commit
	default:
		return meta.Project{}, fmt.Errorf("unknown preset source kind %q", presetResult.Source.Kind)
	}
	return project, nil
}

// validateResume checks that the existing target matches the requested inputs
// and returns its registry. Structural conflicts fail before any write and are
// never auto-deleted.
func validateResume(o *orchestration) (*meta.Record, error) {
	target := o.ctx.target
	info, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, &runError{Code: "metadata_missing", Message: fmt.Sprintf("--resume requires an existing project with %s: %s does not exist", meta.FileName, target), Err: err}
		}
		return nil, &runError{Code: "invalid_target", Message: fmt.Sprintf("inspect target directory %s: %v", target, err), Err: err}
	}
	if !info.IsDir() {
		return nil, &runError{Code: "invalid_target", Message: fmt.Sprintf("target %s is not a directory", target)}
	}
	if isWithin(o.ctx.source.Root(), target) {
		return nil, &runError{Code: "invalid_target", Message: fmt.Sprintf("target directory %s is inside the layout %s", target, o.ctx.source.Root())}
	}
	rec, err := meta.ReadFile(meta.ProjectRoot(target))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, &runError{Code: "metadata_missing", Message: fmt.Sprintf("--resume requires %s in %s; create the project first or remove --resume", meta.FileName, target), Err: err}
		}
		return nil, &runError{Code: "metadata_invalid", Message: fmt.Sprintf("read project metadata: %v", err), Err: err}
	}
	expected := o.project
	if rec.Project.Name != expected.Name {
		return nil, resumeConflict(fmt.Sprintf("target project name %q does not match requested name %q", rec.Project.Name, expected.Name))
	}
	module, err := gomod.Module(target)
	if err != nil {
		return nil, resumeConflict(fmt.Sprintf("read project module: %v", err))
	}
	if module != o.ctx.targetIdentity.module {
		return nil, resumeConflict(fmt.Sprintf("target go.mod module %q does not match --module %q", module, o.ctx.targetIdentity.module))
	}
	if rec.Project.Layout != expected.Layout || rec.Project.Ref != expected.Ref || rec.Project.Commit != expected.Commit {
		return nil, resumeConflict(fmt.Sprintf("target layout source (%s) does not match the requested layout source (%s)", describeLayoutRecord(rec.Project), describeLayoutRecord(expected)))
	}
	if rec.Project.Preset != expected.Preset || rec.Project.PresetRef != expected.PresetRef || rec.Project.PresetCommit != expected.PresetCommit {
		return nil, resumeConflict(fmt.Sprintf("target preset source %q does not match the requested preset source %q", rec.Project.Preset, expected.Preset))
	}
	planned := make(map[string]bool, len(o.apps))
	for _, app := range o.apps {
		planned[app.Name] = true
	}
	for _, app := range rec.Apps {
		if !planned[app.Name] {
			return nil, resumeConflict(fmt.Sprintf("target metadata records app %q which is not in the requested plan; refusing to continue", app.Name))
		}
	}
	return &rec, nil
}

func describeLayoutRecord(p meta.Project) string {
	if p.Ref != "" || p.Commit != "" {
		return fmt.Sprintf("%s (ref %s, commit %s)", p.Layout, p.Ref, p.Commit)
	}
	return p.Layout
}

func resumeConflict(message string) error {
	return &runError{Code: "resume_conflict", Message: message + "; fix the target or use the original inputs"}
}

func buildOrchestrationSteps(o *orchestration, rec *meta.Record) ([]blueprint.Step, error) {
	skeletonStatus := "pending"
	if o.opts.resume {
		skeletonStatus = "satisfied"
	}
	steps := []blueprint.Step{{ID: "skeleton", Kind: "skeleton", Status: skeletonStatus}}

	appStatuses := make(map[string]string, len(o.apps))
	for _, app := range o.apps {
		status := "pending"
		if o.opts.resume {
			s, err := resumeAppStatus(o, rec, app)
			if err != nil {
				return nil, err
			}
			status = s
		}
		appStatuses[app.Name] = status
		steps = append(steps, blueprint.Step{
			ID:         "app:" + app.Name,
			Kind:       "app_new",
			App:        app.Name,
			Layer:      app.Layer,
			Port:       app.Port,
			Components: nonNilStrings(app.Components),
			Status:     status,
		})
	}
	for _, app := range o.apps {
		if len(app.ComponentClosure) == 0 {
			continue
		}
		status := "pending"
		if o.opts.resume {
			s, err := resumeComponentsStatus(o, rec, app, appStatuses[app.Name])
			if err != nil {
				return nil, err
			}
			status = s
		}
		steps = append(steps, blueprint.Step{
			ID:         "components:" + app.Name,
			Kind:       "component_add",
			App:        app.Name,
			Components: nonNilStrings(app.ComponentClosure),
			Status:     status,
		})
	}
	files := docs.ManagedPaths(o.packs)
	docsStatus := "pending"
	if o.opts.resume && docsReady(o.ctx.target, files, o.ctx.source.Root()) {
		docsStatus = "satisfied"
	}
	steps = append(steps, blueprint.Step{ID: "docs:render", Kind: "docs_render", Files: files, Status: docsStatus})
	return steps, nil
}

func resumeAppStatus(o *orchestration, rec *meta.Record, app blueprint.App) (string, error) {
	metaApp := rec.AppByName(app.Name)
	if metaApp == nil {
		if err := apppath.CheckAvailable(o.ctx.target, app.Name); err != nil {
			return "", resumeConflict(fmt.Sprintf("app %q has existing output but is not registered in %s: %v", app.Name, meta.FileName, err))
		}
		return "pending", nil
	}
	if metaApp.Layer != app.Layer || metaApp.Port != app.Port {
		return "", resumeConflict(fmt.Sprintf("app %q is registered with layer %s and port %d but the plan requires layer %s and port %d", app.Name, metaApp.Layer, metaApp.Port, app.Layer, app.Port))
	}
	if dirExists(filepath.Join(o.ctx.target, "app", app.Layer, app.Name)) {
		return "satisfied", nil
	}
	if err := apppath.CheckAvailable(o.ctx.target, app.Name); err != nil {
		return "", resumeConflict(fmt.Sprintf("app %q is partially present and cannot be recreated safely: %v", app.Name, err))
	}
	return "pending", nil
}

func resumeComponentsStatus(o *orchestration, rec *meta.Record, app blueprint.App, appStatus string) (string, error) {
	if appStatus != "satisfied" {
		return "pending", nil
	}
	metaApp := rec.AppByName(app.Name)
	if metaApp == nil {
		return "pending", nil
	}
	installed, err := componentsInstalled(o.ctx.target, *metaApp, app.ComponentClosure, o.catalog)
	if err != nil {
		return "", &runError{Code: "resume_conflict", Message: fmt.Sprintf("check components for app %q: %v; fix the target before resuming", app.Name, err), Err: err}
	}
	if installed {
		return "satisfied", nil
	}
	recorded := make(map[string]bool, len(metaApp.Components))
	for _, comp := range metaApp.Components {
		recorded[comp.Name] = true
	}
	for _, name := range app.ComponentClosure {
		if recorded[name] {
			continue
		}
		if o.catalog == nil {
			return "", &runError{Code: "resume_conflict", Message: "component catalog is unavailable"}
		}
		manifest, err := o.catalog.Manifest(name)
		if err != nil {
			return "", &runError{Code: "resume_conflict", Message: fmt.Sprintf("load component %q: %v", name, err), Err: err}
		}
		appDir := filepath.Join(o.ctx.target, "app", app.Layer, app.Name)
		for _, file := range manifest.Files {
			if fileExists(filepath.Join(appDir, filepath.FromSlash(file.Dst))) {
				return "", resumeConflict(fmt.Sprintf("component %q files exist under app/%s/%s but %s does not record it; run `kratos-kit app component add %s %s --adopt` to register them or remove them", name, app.Layer, app.Name, meta.FileName, app.Name, name))
			}
		}
	}
	return "pending", nil
}

func componentsInstalled(root string, app meta.App, closure []string, catalog component.Catalog) (bool, error) {
	have := make(map[string]bool, len(app.Components))
	for _, comp := range app.Components {
		have[comp.Name] = true
	}
	for _, name := range closure {
		if !have[name] {
			return false, nil
		}
	}
	if catalog == nil {
		return false, fmt.Errorf("component catalog is unavailable")
	}
	file, err := gomod.Read(filepath.Join(root, "go.mod"))
	if err != nil {
		return false, fmt.Errorf("read go.mod: %w", err)
	}
	appDir := filepath.Join(root, "app", app.Layer, app.Name)
	for _, name := range closure {
		manifest, err := catalog.Manifest(name)
		if err != nil {
			return false, fmt.Errorf("load component %q: %w", name, err)
		}
		for _, file := range manifest.Files {
			info, err := os.Stat(filepath.Join(appDir, filepath.FromSlash(file.Dst)))
			if err != nil || info.IsDir() {
				return false, nil
			}
		}
		for _, protoFile := range manifest.ProtoFiles {
			info, err := os.Stat(filepath.Join(appDir, filepath.FromSlash(protoFile.Dst)))
			if err != nil || info.IsDir() {
				return false, nil
			}
		}
		for _, rel := range install.ProjectPaths(manifest) {
			info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil || info.IsDir() {
				return false, nil
			}
		}
		missing, err := install.MissingSeams(root, app, manifest, catalog)
		if err != nil {
			return false, err
		}
		if len(missing) > 0 {
			return false, nil
		}
		for _, mod := range manifest.Modules {
			if gomod.RequireVersion(file, mod.Path) == "" {
				return false, nil
			}
			for _, declaredTool := range mod.Tools {
				if !gomod.HasTool(file, declaredTool) {
					return false, nil
				}
			}
		}
	}
	return true, nil
}

func computeDocsActions(target string, files []string, layoutRoot string, resume bool) []docsAction {
	out := make([]docsAction, 0, len(files))
	for _, rel := range files {
		action := "create"
		if info, err := os.Stat(filepath.Join(target, filepath.FromSlash(rel))); err == nil && !info.IsDir() {
			if resume {
				action = docsActionForResume(target, rel, layoutRoot)
			} else {
				action = "skip-existing"
			}
		}
		out = append(out, docsAction{Path: rel, Action: action})
	}
	return out
}

func needsToolPreflight(steps []blueprint.Step) bool {
	for _, step := range steps {
		if (step.Kind == "app_new" || step.Kind == "component_add") && step.Status != "satisfied" {
			return true
		}
	}
	return false
}

func (o *orchestration) execute() error {
	for i := range o.steps {
		step := &o.steps[i]
		if step.Status == "satisfied" {
			continue
		}
		switch step.Kind {
		case "skeleton":
			if err := o.executeSkeleton(); err != nil {
				return o.stepError("skeleton", err)
			}
		case "app_new":
			app, ok := o.appByName[step.App]
			if !ok {
				return o.stepError(step.ID, fmt.Errorf("app %q is not in the plan", step.App))
			}
			err := appnew.Run(appnew.RunOptions{
				ProjectRoot: o.ctx.target,
				Name:        app.Name,
				Layer:       app.Layer,
				Port:        app.Port,
				Runner:      o.runner,
				Stdout:      io.Discard,
				Err:         o.stderr,
			})
			if err != nil {
				return o.stepError(step.ID, err)
			}
		case "component_add":
			rec, err := meta.Load(meta.ProjectRoot(o.ctx.target))
			if err != nil {
				return o.stepError(step.ID, err)
			}
			app := rec.AppByName(step.App)
			if app == nil {
				return o.stepError(step.ID, fmt.Errorf("app %q is not registered in %s", step.App, meta.FileName))
			}
			err = install.Run(install.Options{
				ProjectRoot: o.ctx.target,
				App:         *app,
				Names:       step.Components,
				Catalog:     o.catalog,
				Runner:      o.runner,
				Stdout:      io.Discard,
				Err:         o.stderr,
			})
			if err != nil {
				return o.stepError(step.ID, err)
			}
		case "docs_render":
			if err := o.renderInitialDocs(); err != nil {
				return o.stepError(step.ID, err)
			}
		}
		step.Status = "done"
	}
	return nil
}

func (o *orchestration) executeSkeleton() error {
	target := o.ctx.target
	existed := false
	if _, err := os.Lstat(target); err == nil {
		existed = true
	}
	snap := snapshot.Take(target, []string{"."}, nil)
	fail := func(err error) error {
		if restoreErr := snap.Restore(); restoreErr != nil {
			_, _ = fmt.Fprintf(o.stderr, "rollback: %v\n", restoreErr)
		}
		if !existed {
			_ = os.RemoveAll(target)
		}
		return err
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fail(fmt.Errorf("create target directory %s: %v", target, err))
	}
	if _, err := copyEntries(o.ctx.source.Root(), target, o.entries, o.ctx.rewriter, o.skipExisting); err != nil {
		return fail(err)
	}
	if _, err := createEmptyDirs(target); err != nil {
		return fail(err)
	}
	if err := meta.WriteFile(meta.ProjectRoot(target), meta.Record{
		Schema:  meta.Schema,
		Project: o.project,
	}); err != nil {
		return fail(fmt.Errorf("write project metadata: %v", err))
	}
	return nil
}

func (o *orchestration) stepError(stepID string, err error) error {
	message := fmt.Sprintf("step %s failed: %v; resume with: %s", stepID, err, o.resumeHint)
	return &runError{
		Code:    "step_failed",
		Message: message,
		Details: []errorDetail{{Path: stepID, Code: "step_failed", Message: err.Error()}},
		Err:     err,
	}
}

func buildResumeHint(dirArg string, opts newOptions) string {
	parts := []string{"kratos-kit", "project", "new", shellArg(dirArg), "--module", shellArg(opts.module)}
	if opts.name != "" {
		parts = append(parts, "--name", shellArg(opts.name))
	}
	if opts.envPrefix != "" {
		parts = append(parts, "--env-prefix", shellArg(opts.envPrefix))
	}
	if opts.layout != "" {
		parts = append(parts, "--layout", shellArg(opts.layout))
	}
	if opts.ref != "" {
		parts = append(parts, "--ref", shellArg(opts.ref))
	}
	if opts.preset != "" {
		parts = append(parts, "--preset", shellArg(opts.preset))
	}
	if opts.presetRef != "" {
		parts = append(parts, "--preset-ref", shellArg(opts.presetRef))
	}
	if opts.blueprint != "" {
		parts = append(parts, "--blueprint", shellArg(opts.blueprint))
	}
	if opts.adrDir != "" {
		parts = append(parts, "--adr-dir", shellArg(opts.adrDir))
	}
	parts = append(parts, "--resume")
	return strings.Join(parts, " ")
}

func shellArg(value string) string {
	if value == "" {
		return "''"
	}
	if strings.ContainsAny(value, " \t\n'\"$`\\") {
		return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
	}
	return value
}

func mapBlueprintFailure(err error) error {
	if _, ok := errors.AsType[*preset.Error](err); ok {
		return mapPresetOnlyFailure(err)
	}
	if failure, ok := errors.AsType[*blueprint.Failure](err); ok {
		code := "invalid_blueprint"
		if len(failure.Errors) > 0 && allSameErrorCode(failure.Errors, failure.Errors[0].Code) &&
			(failure.Errors[0].Code == "preset_not_found" || failure.Errors[0].Code == "invalid_preset" || failure.Errors[0].Code == "blueprint_not_found") {
			code = failure.Errors[0].Code
		}
		details := make([]errorDetail, 0, len(failure.Errors))
		for _, entry := range failure.Errors {
			details = append(details, errorDetail{Path: entry.Path, Code: entry.Code, Message: entry.Message})
		}
		return &runError{Code: code, Message: failure.Error(), Details: details, Err: err}
	}
	return &runError{Code: "invalid_blueprint", Message: err.Error(), Err: err}
}

func mapPresetOnlyFailure(err error) error {
	if pe, ok := errors.AsType[*preset.Error](err); ok {
		code := pe.Code
		if code == "" {
			code = "invalid_preset"
		}
		details := make([]errorDetail, 0, len(pe.Details))
		for _, detail := range pe.Details {
			details = append(details, errorDetail{Path: detail.Path, Code: detail.Code, Message: detail.Message})
		}
		message := pe.Error()
		if message == "" {
			message = err.Error()
		}
		return &runError{Code: code, Message: message, Details: details, Err: err}
	}
	if failure, ok := errors.AsType[*blueprint.Failure](err); ok {
		details := make([]errorDetail, 0, len(failure.Errors))
		for _, entry := range failure.Errors {
			details = append(details, errorDetail{Path: entry.Path, Code: entry.Code, Message: entry.Message})
		}
		return &runError{Code: "invalid_preset", Message: failure.Error(), Details: details, Err: err}
	}
	return &runError{Code: "invalid_preset", Message: err.Error(), Err: err}
}

func allSameErrorCode(errors []blueprint.ValidationError, code string) bool {
	if len(errors) == 0 {
		return false
	}
	for _, entry := range errors {
		if entry.Code != code {
			return false
		}
	}
	return true
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return slices.Clone(values)
}
