// Package install installs components into a generated application: it renders
// the component's owned files and assembly-seam fragments, respects the four
// install states, applies the go.mod version policy, regenerates compile
// artifacts through the tool runner and writes project metadata last. Any
// failure rolls the whole run back: files that existed before the run are
// restored and files created by the run are removed.
package install

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// Options carries one `app component add` invocation.
type Options struct {
	// ProjectRoot is the absolute project directory.
	ProjectRoot string
	// App is the metadata entry of the application to install into.
	App meta.App
	// Names are the components the user asked for, in command order.
	Names []string
	// Catalog serves component manifests and template files.
	Catalog component.Catalog
	// Runner generates compile artifacts and install checks.
	Runner tool.ToolRunner
	// Stdout receives the --dry-run and --check plan and the install summary.
	Stdout io.Writer
	// Err receives non-fatal notices such as module cache side effects.
	Err io.Writer

	Adopt  bool
	DryRun bool
	Check  bool
}

// Run installs the named components into the application described by opts.
// The components' requires edges are resolved and installed before them; a
// component already complete in the app is a no-op, so repeated installs are
// idempotent. Metadata is written only after the whole run succeeds.
func Run(opts Options) error {
	if err := validate(opts); err != nil {
		return err
	}
	r, err := newRun(opts)
	if err != nil {
		return err
	}
	manifests, err := r.resolve()
	if err != nil {
		return err
	}
	r.manifests = manifests
	changes, err := r.buildChanges(manifests)
	if err != nil {
		return err
	}
	if !changes.hasWork() && !r.opts.Check && !r.opts.Adopt {
		return nil
	}
	if r.opts.DryRun || r.opts.Check {
		return r.report(changes, manifests)
	}
	if err := r.apply(changes); err != nil {
		return err
	}
	return nil
}

// validate checks the request shape before anything touches the project.
func validate(opts Options) error {
	if opts.Catalog == nil {
		return fmt.Errorf("component catalog is unavailable")
	}
	if opts.Runner == nil {
		return fmt.Errorf("tool runner is unavailable")
	}
	if opts.ProjectRoot == "" {
		return fmt.Errorf("project root is required")
	}
	if opts.App.Name == "" {
		return fmt.Errorf("app name is required")
	}
	switch opts.App.Layer {
	case "service", "interface":
	default:
		return fmt.Errorf("app %q has invalid layer %q, want service or interface", opts.App.Name, opts.App.Layer)
	}
	if opts.App.Port < 0 {
		return fmt.Errorf("app %q has negative port %d", opts.App.Name, opts.App.Port)
	}
	if len(opts.Names) == 0 {
		return fmt.Errorf("no component requested")
	}
	if opts.DryRun && opts.Check {
		return fmt.Errorf("--dry-run and --check are mutually exclusive")
	}
	want := map[string]int{}
	for _, name := range opts.Names {
		if !naming.ValidName(name) {
			return fmt.Errorf("invalid component name %q", name)
		}
		want[name]++
		if want[name] > 1 {
			return fmt.Errorf("component %q is requested twice", name)
		}
	}
	return nil
}

// run carries the resolved request plus the per-run template data.
type run struct {
	opts   Options
	root   string
	appDir string
	module string
	data   installData
	// manifests is the resolved component order of this run, dependencies
	// first, used for metadata registration under --adopt.
	manifests []component.Manifest
	// dataMessagePlanned reports whether this run already planned creation of
	// the shared Data config message, so several data components in one
	// install create it once.
	dataMessagePlanned bool
}

// installData is the template value shared by component-owned templates and
// seam fragments.
type installData struct {
	Module    string
	Name      string
	Layer     string
	EnvPrefix string
	Component string
	AppDir    string
	ConfDir   string
}

// newRun resolves the module and the app-relative paths shared by every
// component of the run.
func newRun(opts Options) (*run, error) {
	module, err := gomod.Module(opts.ProjectRoot)
	if err != nil {
		return nil, fmt.Errorf("read module: %w", err)
	}
	appDir := filepath.ToSlash(filepath.Join("app", opts.App.Layer, opts.App.Name))
	r := &run{
		opts:   opts,
		root:   opts.ProjectRoot,
		appDir: appDir,
		module: module,
		data: installData{
			Module:    module,
			Name:      opts.App.Name,
			Layer:     opts.App.Layer,
			EnvPrefix: naming.EnvPrefixFromName(opts.App.Name),
			AppDir:    appDir,
			ConfDir:   filepath.ToSlash(filepath.Join(appDir, "internal", "conf")),
		},
	}
	return r, nil
}

// resolve orders the requested components with their requires edges
// dependencies-first, reporting an error for an unknown component, a layer the
// app does not allow, or a dependency cycle.
func (r *run) resolve() ([]component.Manifest, error) {
	ordered := make([]string, 0, len(r.opts.Names))
	visiting := map[string]bool{}
	done := map[string]bool{}
	var visit func(name string) error
	visit = func(name string) error {
		switch {
		case done[name]:
			return nil
		case visiting[name]:
			return fmt.Errorf("component dependency cycle through %q", name)
		}
		known, err := r.opts.Catalog.Known(name)
		if err != nil {
			return err
		}
		if !known {
			return fmt.Errorf("component %q is not in the component catalog", name)
		}
		manifest, err := r.opts.Catalog.Manifest(name)
		if err != nil {
			return err
		}
		if !contains(manifest.Layers, r.opts.App.Layer) {
			return fmt.Errorf("component %q does not allow the %s layer (allowed layers: %s)", name, r.opts.App.Layer, strings.Join(manifest.Layers, ", "))
		}
		visiting[name] = true
		for _, req := range manifest.Requires {
			if err := visit(req); err != nil {
				return err
			}
		}
		visiting[name] = false
		done[name] = true
		ordered = append(ordered, name)
		return nil
	}
	for _, name := range r.opts.Names {
		if err := visit(name); err != nil {
			return nil, err
		}
	}
	manifests := make([]component.Manifest, 0, len(ordered))
	for _, name := range ordered {
		manifest, err := r.opts.Catalog.Manifest(name)
		if err != nil {
			return nil, err
		}
		manifests = append(manifests, manifest)
	}
	return manifests, nil
}

// toolRequest derives the tool runner request for this app's compile
// artifacts. Buf resolves --path from the project root, so the conf path
// stays app-directory-relative.
func (r *run) toolRequest() tool.Request {
	return tool.Request{
		ProjectRoot: r.root,
		AppDir:      r.appDir,
		ConfPath:    r.data.ConfDir,
	}
}

// contains reports whether list holds s.
func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// sortedNames sorts a copy of names so reports are deterministic.
func sortedNames(names []string) []string {
	out := append([]string(nil), names...)
	sort.Strings(out)
	return out
}
