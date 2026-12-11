package install

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// apply snapshots and writes the plan, runs the tool steps, and writes
// metadata last. Any failure rolls the whole run back: snapshotted files are
// restored and files this run created are removed.
func (r *run) apply(changes *changes) error {
	r.preExisting = scanAppTree(r.root, r.appDir)

	// legacy marks --adopt on a pre-component (v1) project: its files carry
	// no kratos-kit seams, so the run registers the existing install without
	// rewriting them. Computed before any write changes the conf.proto.
	legacy := r.opts.Adopt && !r.sharedConfHasSeams()

	snapshot := map[string]string{}
	// rootSnapshot holds project-root files (mise.toml): rollback restores
	// them by their root-relative names, unlike appDir-relative targets.
	rootSnapshot := map[string]string{}
	rootCreated := []string{}
	created := []string{}
	snapshotTarget := func(target string) {
		path := filepath.Join(r.root, filepath.FromSlash(filepath.Join(r.appDir, target)))
		if _, err := os.Stat(path); err != nil {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		snapshot[target] = string(data)
	}
	snapshotRoot := func(rel string) {
		path := filepath.Join(r.root, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		rootSnapshot[rel] = string(data)
	}
	fail := func(err error) error {
		if os.Getenv("KIT_NO_ROLLBACK") == "" {
			r.rollback(snapshot, created)
			r.rollbackRoot(rootSnapshot, rootCreated)
		}
		return err
	}

	// Owned leaf files first.
	for _, entry := range changes.entries {
		if entry.kind != changeFile {
			continue
		}
		snapshotTarget(entry.Target)
		if err := writeAppFile(r.root, r.appDir, entry.Target, entry.Fragment, &created); err != nil {
			return fail(err)
		}
	}

	// go.mod requirements; the file sits at the project root, so it is
	// snapshotted by its own root-relative name, like mise.toml.
	if hasDepChanges(changes, "go.mod") {
		snapshotRoot("go.mod")
		if err := r.writeGoMod(changes); err != nil {
			return fail(err)
		}
	}

	// mise.toml tool entries; the file sits at the project root, so it is
	// snapshotted by its own root-relative name and removed on rollback when
	// this run created it.
	if hasDepChanges(changes, "mise.toml") {
		misePath := filepath.Join(r.root, "mise.toml")
		miseExisted := false
		if _, err := os.Stat(misePath); err == nil {
			miseExisted = true
		}
		snapshotRoot("mise.toml")
		if err := r.writeMiseTools(changes); err != nil {
			return fail(err)
		}
		if !miseExisted {
			rootCreated = append(rootCreated, "mise.toml")
		}
	}

	// Seam fragments folded into their targets.
	for _, group := range groupSeams(changes.entries) {
		snapshotTarget(group.target)
		updated, err := renderSeams(group.target, r.current(group.target), group.changes, legacy)
		if err != nil {
			return fail(err)
		}
		if err := writeAppFile(r.root, r.appDir, group.target, updated, &created); err != nil {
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

// current returns the current bytes of an app-relative target.
func (r *run) current(target string) string {
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(filepath.Join(r.appDir, target))))
	if err != nil {
		return ""
	}
	return string(data)
}

// writeAppFile writes an app-relative file, tracking created files for
// rollback and gofmt-ing Go output.
func writeAppFile(root, appDir, target, content string, created *[]string) error {
	path := filepath.Join(root, filepath.FromSlash(filepath.Join(appDir, target)))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", target, err)
	}
	if strings.HasSuffix(target, ".go") {
		formatted, err := gofmtSource([]byte(content))
		if err != nil {
			return fmt.Errorf("gofmt %s: %w", target, err)
		}
		content = string(formatted)
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		*created = append(*created, target)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	return nil
}

// rollback restores snapshotted files and removes files this run created
// under the app directory, including tool artifacts, then prunes directories
// the run emptied. Module downloads and the build cache are external effects
// and are not rolled back.
func (r *run) rollback(snapshot map[string]string, created []string) {
	for target, content := range snapshot {
		path := filepath.Join(r.root, filepath.FromSlash(filepath.Join(r.appDir, target)))
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			fmt.Fprintf(r.opts.Err, "rollback: restore %s: %v\n", target, err)
		}
	}
	for _, target := range created {
		_ = os.Remove(filepath.Join(r.root, filepath.FromSlash(filepath.Join(r.appDir, target))))
	}
	r.removeNewTree()
}

// removeNewTree removes every file under the app directory that did not
// exist before the run, then prunes directories the run emptied.
func (r *run) removeNewTree() {
	var removed []string
	_ = filepath.WalkDir(filepath.Join(r.root, filepath.FromSlash(r.appDir)), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if r.preExisting[filepath.ToSlash(strings.TrimPrefix(path, r.root+string(filepath.Separator)))] {
			return nil
		}
		removed = append(removed, path)
		return nil
	})
	sort.Sort(sort.Reverse(sort.StringSlice(removed)))
	for _, path := range removed {
		_ = os.Remove(path)
	}
	pruneAppDirs(r.root, r.appDir)
}

// pruneAppDirs removes directories under appDir that are now empty.
func pruneAppDirs(root, appDir string) {
	var dirs []string
	_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(appDir)), func(path string, entry os.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return nil
		}
		dirs = append(dirs, path)
		return nil
	})
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err == nil && len(entries) == 0 {
			_ = os.Remove(dir)
		}
	}
}

// scanAppTree records every existing file under appDir, so a failed run can
// tell its own new files from pre-existing ones.
func scanAppTree(root, appDir string) map[string]bool {
	existing := map[string]bool{}
	_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(appDir)), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		existing[filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))] = true
		return nil
	})
	return existing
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

// rollbackRoot restores project-root files the run snapshotted and removes
// root files this run created (for example a mise.toml written from
// nothing).
func (r *run) rollbackRoot(snapshot map[string]string, created []string) {
	for rel, content := range snapshot {
		path := filepath.Join(r.root, filepath.FromSlash(rel))
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			fmt.Fprintf(r.opts.Err, "rollback: restore %s: %v\n", rel, err)
		}
	}
	for _, rel := range created {
		_ = os.Remove(filepath.Join(r.root, filepath.FromSlash(rel)))
	}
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
		if entry.kind != changeFile && entry.kind != changeSeam && entry.kind != changeDep {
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
