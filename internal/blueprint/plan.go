package blueprint

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/docs"
	"github.com/dxinli/kratos-kit/internal/meta"
)

type projectState struct {
	displayDir string
	absDir     string
	exists     bool
	record     *meta.Record
}

// Plan validates the blueprint and expands it into deterministic steps. It
// never writes files or metadata. Project context is read when ProjectDir is
// set or kratos-kit.toml is found searching upward from the current directory.
func Plan(opts Options) (*PlanResult, error) {
	result, err := resolveBlueprint(opts)
	if err != nil {
		return nil, err
	}
	defer func() { _ = result.Close() }()

	cwd, err := os.Getwd()
	if err != nil {
		return nil, &Failure{Path: result.Path, Errors: []ValidationError{{
			Path:    "project",
			Code:    "schema_invalid",
			Message: fmt.Sprintf("resolve working directory: %v", err),
		}}}
	}
	state, err := resolveProjectState(opts, cwd)
	if err != nil {
		return nil, &Failure{Path: result.Path, Errors: []ValidationError{{
			Path:    "project",
			Code:    "metadata_invalid",
			Message: fmt.Sprintf("read project metadata: %v", err),
		}}}
	}

	ordered := OrderApps(result.Apps)

	steps := make([]Step, 0, len(ordered)*2+1)
	for _, app := range ordered {
		components := nonNil(slices.Clone(app.Components))
		steps = append(steps, Step{
			ID:         "app:" + app.Name,
			Kind:       "app_new",
			App:        app.Name,
			Layer:      app.Layer,
			Port:       app.Port,
			Components: components,
			Status:     appStatus(state, app),
		})
	}
	for _, app := range ordered {
		if len(app.ComponentClosure) == 0 {
			continue
		}
		closure := nonNil(slices.Clone(app.ComponentClosure))
		steps = append(steps, Step{
			ID:         "components:" + app.Name,
			Kind:       "component_add",
			App:        app.Name,
			Components: closure,
			Status:     componentsStatus(state, app),
		})
	}
	files := docs.ManagedPaths(result.Packs)
	steps = append(steps, Step{
		ID:     "docs:render",
		Kind:   "docs_render",
		Files:  files,
		Status: docsStatus(state, files),
	})

	return &PlanResult{
		OK:        true,
		Blueprint: result.Path,
		Preset:    result.Info(),
		Project:   Project{Dir: state.displayDir, Exists: state.exists},
		Packs:     nonNil(slices.Clone(result.Packs)),
		Steps:     steps,
		Warnings:  nonNil(slices.Clone(result.Warnings)),
	}, nil
}

func resolveProjectState(opts Options, cwd string) (projectState, error) {
	if opts.ProjectDir != "" {
		abs, err := filepath.Abs(opts.ProjectDir)
		if err != nil {
			return projectState{}, err
		}
		rec, exists, err := loadProjectRecord(filepath.Join(abs, meta.FileName))
		if err != nil {
			return projectState{}, err
		}
		return projectState{
			displayDir: filepath.ToSlash(opts.ProjectDir),
			absDir:     abs,
			exists:     exists,
			record:     rec,
		}, nil
	}
	root := meta.FindProjectRoot(cwd)
	if root == "" {
		return projectState{displayDir: ".", exists: false}, nil
	}
	rec, exists, err := loadProjectRecord(filepath.Join(root, meta.FileName))
	if err != nil {
		return projectState{}, err
	}
	display := "."
	if root != cwd {
		if rel, err := filepath.Rel(cwd, root); err == nil {
			display = filepath.ToSlash(rel)
		} else {
			display = filepath.ToSlash(root)
		}
	}
	return projectState{
		displayDir: display,
		absDir:     root,
		exists:     exists,
		record:     rec,
	}, nil
}

func loadProjectRecord(path string) (*meta.Record, bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if info.IsDir() {
		return nil, false, fmt.Errorf("%s is a directory", path)
	}
	rec, err := meta.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	return &rec, true, nil
}

func appStatus(state projectState, app App) string {
	if !state.exists || state.record == nil {
		return "pending"
	}
	metaApp := state.record.AppByName(app.Name)
	if metaApp != nil && metaApp.Layer == app.Layer && metaApp.Port == app.Port {
		return "satisfied"
	}
	return "pending"
}

func componentsStatus(state projectState, app App) string {
	if !state.exists || state.record == nil {
		return "pending"
	}
	metaApp := state.record.AppByName(app.Name)
	if metaApp == nil {
		return "pending"
	}
	have := make(map[string]bool, len(metaApp.Components))
	for _, comp := range metaApp.Components {
		have[comp.Name] = true
	}
	for _, name := range app.ComponentClosure {
		if !have[name] {
			return "pending"
		}
	}
	return "satisfied"
}

func docsStatus(state projectState, files []string) string {
	if !state.exists || state.absDir == "" {
		return "pending"
	}
	for _, rel := range files {
		info, err := os.Stat(filepath.Join(state.absDir, filepath.FromSlash(rel)))
		if err != nil || !info.Mode().IsRegular() {
			return "pending"
		}
	}
	return "satisfied"
}

// OrderApps returns a copy of apps in the fixed orchestration order:
// service, admin, interface, then app name.
func OrderApps(apps []App) []App {
	ordered := slices.Clone(apps)
	layerRank := func(layer string) int {
		switch layer {
		case "service":
			return 0
		case "admin":
			return 1
		case "interface":
			return 2
		default:
			return 3
		}
	}
	slices.SortStableFunc(ordered, func(a, b App) int {
		if ra, rb := layerRank(a.Layer), layerRank(b.Layer); ra != rb {
			return ra - rb
		}
		return strings.Compare(a.Name, b.Name)
	})
	return ordered
}
