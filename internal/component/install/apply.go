package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/render"
	"github.com/dxinli/kratos-kit/internal/snapshot"
)

// apply snapshots the pre-run tree, writes the plan, runs the tool steps, and
// writes metadata last. Any failure restores the tree the run started from.
func (r *run) apply(changes *changes) error {
	// legacy marks --adopt on a pre-component (v1) project: its files carry
	// no kratos-kit seams, so the run registers the existing install without
	// rewriting them. Computed before any write changes the conf.proto.
	legacy := r.opts.Adopt && !r.sharedConfHasSeams()

	// The app directory and the project-root files the run or its tool steps
	// may rewrite are the rollback authority: buf and wire rewrite compile
	// artifacts no change entry tracks (conf.pb.go, wire_gen.go), and tidy
	// rewrites go.sum, so a failed run restores the pre-run tree.
	projectFiles := []string{"go.mod", "go.sum", "mise.toml", meta.FileName}
	for _, manifest := range r.manifests {
		projectFiles = append(projectFiles, ProjectPaths(manifest)...)
	}
	snap := snapshot.Take(r.root, []string{r.appDir, "deploy/compose/dev", "script/gen.d", "script/setup.d"}, projectFiles)
	fail := func(err error) error {
		if restoreErr := snap.Restore(); restoreErr != nil {
			_, _ = fmt.Fprintf(r.opts.Err, "rollback: %v\n", restoreErr)
		}
		return err
	}

	// Owned leaf files first.
	for _, entry := range changes.entries {
		if entry.kind != changeFile {
			continue
		}
		if entry.Root {
			if err := writeProjectFile(r.root, entry.Target, entry.Fragment); err != nil {
				return fail(err)
			}
			continue
		}
		if err := writeAppFile(r.root, r.appDir, entry.Target, entry.Fragment); err != nil {
			return fail(err)
		}
	}

	// go.mod requirements; the file sits at the project root, so the snapshot
	// restores it by its own root-relative name.
	if hasDepChanges(changes, "go.mod") {
		if err := r.writeGoMod(changes); err != nil {
			return fail(err)
		}
	}

	// mise.toml tool entries; the file sits at the project root and the
	// snapshot removes it on rollback when this run created it.
	if hasDepChanges(changes, "mise.toml") {
		if err := r.writeMiseTools(changes); err != nil {
			return fail(err)
		}
	}

	// Seam fragments folded into their targets.
	for _, group := range groupSeams(changes.entries) {
		updated, err := renderSeams(group.target, r.current(group.target), group.changes, legacy)
		if err != nil {
			return fail(err)
		}
		if err := writeAppFile(r.root, r.appDir, group.target, updated); err != nil {
			return fail(err)
		}
	}

	// Tool steps: preflight, conf artifacts, tidy, wire, build. Tidy runs
	// before wire because wire type-checks the app packages and needs the
	// new requires resolvable in go.sum; it is idempotent, so the build
	// step still proves the final tree compiles.
	req := r.toolRequest()
	if err := r.opts.Runner.Preflight(req); err != nil {
		return fail(err)
	}
	if needsConf(changes) {
		if err := r.opts.Runner.GenerateConf(req); err != nil {
			return fail(err)
		}
	}
	if err := r.opts.Runner.Tidy(req); err != nil {
		return fail(err)
	}
	if err := r.opts.Runner.GenerateWire(req); err != nil {
		return fail(err)
	}
	if err := r.opts.Runner.Build(req); err != nil {
		return fail(err)
	}

	// Metadata last: the app entry records the components this run installed.
	components := registeredComponents(changes, r.manifests, r.opts.Adopt)
	rec, err := meta.Load(meta.ProjectRoot(r.root))
	if err != nil {
		return fail(err)
	}
	app := rec.AppByName(r.opts.App.Name)
	if app == nil {
		return fail(fmt.Errorf("app %q is not registered in %s", r.opts.App.Name, meta.FileName))
	}
	for _, component := range components {
		app.Components = replaceComponent(app.Components, component)
	}
	if err := meta.WriteFile(meta.ProjectRoot(r.root), rec); err != nil {
		return fail(err)
	}
	return nil
}

// writeProjectFile writes a project-relative file owned by a component.
func writeProjectFile(root, target, content string) error {
	path := filepath.Join(root, filepath.FromSlash(target))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", target, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	return nil
}

// current returns the current bytes of an app-relative target.
func (r *run) current(target string) string {
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(filepath.Join(r.appDir, target))))
	if err != nil {
		return ""
	}
	return string(data)
}

// writeAppFile writes an app-relative file and gofmt-s Go output.
func writeAppFile(root, appDir, target, content string) error {
	path := filepath.Join(root, filepath.FromSlash(filepath.Join(appDir, target)))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", target, err)
	}
	if strings.HasSuffix(target, ".go") {
		formatted, err := render.GoSource(target, content)
		if err != nil {
			return err
		}
		content = formatted
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	return nil
}

// hasDepChanges reports whether the plan writes entries of one dep kind.
func hasDepChanges(changes *changes, kind string) bool {
	for _, entry := range changes.entries {
		if entry.kind == changeDep && entry.Dep != nil && entry.Dep.Kind == kind && entry.Dep.Added {
			return true
		}
	}
	return false
}

// needsConf reports whether the plan touched a proto file, so the conf
// artifacts must be regenerated before wire.
func needsConf(changes *changes) bool {
	for _, entry := range changes.entries {
		if entry.kind == changeFile && strings.HasSuffix(entry.Target, ".proto") {
			return true
		}
	}
	return false
}

// registeredComponents returns the components the app entry must record,
// deduplicated, in manifest order. A component that only contributed
// dependency or tool entries (for example --adopt over existing files) still
// registers, because the run installed its dependencies. Under --adopt every
// resolved component registers: registering existing files is the point of
// the flag.
func registeredComponents(changes *changes, manifests []component.Manifest, adopt bool) []meta.Component {
	components := []meta.Component{}
	if adopt {
		for _, manifest := range manifests {
			components = append(components, meta.Component{Name: manifest.Name, Source: "embedded"})
		}
		return components
	}
	for _, entry := range changes.entries {
		if entry.kind != changeFile && entry.kind != changeSeam && entry.kind != changeDep && entry.kind != changeRegister {
			continue
		}
		if !hasComponent(components, entry.Component) {
			components = append(components, meta.Component{Name: entry.Component, Source: "embedded"})
		}
	}
	return components
}

// hasComponent reports whether components records name.
func hasComponent(components []meta.Component, name string) bool {
	for _, component := range components {
		if component.Name == name {
			return true
		}
	}
	return false
}

// replaceComponent replaces or appends one component in an app's list.
func replaceComponent(components []meta.Component, want meta.Component) []meta.Component {
	for i, component := range components {
		if component.Name == want.Name {
			components[i] = want
			return components
		}
	}
	return append(components, want)
}
