package init

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/apppath"
	"github.com/dxinli/kratos-kit/internal/gitsource"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/layout"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/naming"
)

// initOptions carries the optional identity pins of project init. A local
// --layout is recorded as a project-root-relative path; a git URL is recorded
// with its resolved ref and commit, the same way project new records it.
type initOptions struct {
	layout    string
	ref       string
	reconcile bool
}

// NewCommand returns the kratos-kit project init command.
func NewCommand() *cobra.Command {
	var opts initOptions
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Register an existing project in kratos-kit.toml",
		Long: `Scan an existing project (go.mod, app/**, configs/config.yaml, Compose
fragments) and write the project registry kratos-kit.toml.

Kit writes the registry; humans and agents read it. Components are left
empty: use "kratos-kit app component add --adopt" to register existing
component installations afterwards.

--reconcile applies to a registry that already exists: it adds app entries
the file system has but the registry does not describe, preserving the
project entry and every existing app and component entry.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runInit(opts, cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&opts.layout, "layout", "", "layout source: local path (relative to project root) or git URL (default: built-in layout)")
	cmd.Flags().StringVar(&opts.ref, "ref", "", "git ref for a remote layout (not supported for local layouts)")
	cmd.Flags().BoolVar(&opts.reconcile, "reconcile", false, "add app entries missing from an existing registry; existing entries are preserved")
	return cmd
}

// runInit takes over an existing project: it locates the project root by
// walking up from the working directory to the nearest go.mod, infers
// project and app entries from the filesystem, and writes kratos-kit.toml.
// It refuses when a registry already exists unless --reconcile is set, and
// never modifies code.
func runInit(opts initOptions, stdout io.Writer) error {
	root, err := gomod.FindProjectRoot(".")
	if err != nil {
		return err
	}
	module, err := gomod.Module(root)
	if err != nil {
		return err
	}

	existing, err := meta.Load(meta.ProjectRoot(root))
	switch {
	case err == nil:
		if !opts.reconcile {
			return fmt.Errorf("%s already exists; project init refuses to overwrite an existing registry (use --reconcile to add missing app entries, or remove it to re-register)", meta.FileName)
		}
		return reconcileRegistry(root, module, existing, opts, stdout)
	case !errors.Is(err, meta.ErrMetadataMissing):
		return err
	case opts.reconcile:
		return fmt.Errorf("%s does not exist; run `kratos-kit project init` without --reconcile first", meta.FileName)
	}

	project, err := initProject(root, module, opts)
	if err != nil {
		return err
	}

	apps, err := scanApps(root, module)
	if err != nil {
		return err
	}

	rec := meta.Record{
		Schema:  meta.Schema,
		Project: project,
		Apps:    apps,
	}
	if err := meta.WriteFile(meta.ProjectRoot(root), rec); err != nil {
		return err
	}

	printInitSummary(stdout, rec)
	return nil
}

// reconcileRegistry adds app entries the filesystem has but the existing
// registry does not describe. The project entry and every existing app and
// component entry stand verbatim; components remain an explicit --adopt
// decision. The registry is written only when an app entry is added, so a
// reconcile with nothing to do stays byte-identical.
func reconcileRegistry(root, module string, rec meta.Record, opts initOptions, stdout io.Writer) error {
	if opts.layout != "" || opts.ref != "" {
		return fmt.Errorf("project init --reconcile preserves the existing project entry; --layout and --ref are not allowed")
	}
	apps, err := scanApps(root, module)
	if err != nil {
		return err
	}
	added := make([]string, 0, len(apps))
	for _, app := range apps {
		if existing := rec.AppByName(app.Name); existing != nil {
			if existing.Layer != app.Layer {
				return fmt.Errorf("app %q is registered as %s but its directory is app/%s/%s; reconcile will not change the layer", app.Name, existing.Layer, app.Layer, app.Name)
			}
			continue
		}
		rec.Apps = append(rec.Apps, app)
		added = append(added, app.Name)
	}
	if len(added) > 0 {
		if err := meta.WriteFile(meta.ProjectRoot(root), rec); err != nil {
			return err
		}
	}

	printInitSummary(stdout, rec)
	if len(added) == 0 {
		_, _ = fmt.Fprintln(stdout, "Reconcile: no missing app entries")
	} else {
		_, _ = fmt.Fprintf(stdout, "Reconcile: registered %s\n", strings.Join(added, ", "))
	}
	return nil
}

// initProject builds the project entry: name from the module's last segment,
// layout/ref/commit only when the user pinned them. Git URLs resolve through
// the same machinery project new uses; a local path is stored relative to the project
// root with forward slashes.
func initProject(root string, module string, opts initOptions) (meta.Project, error) {
	project := meta.Project{Name: projectName(module)}

	if opts.layout == "" {
		if opts.ref != "" {
			return meta.Project{}, fmt.Errorf("--ref requires a git URL layout; the default layout is built-in")
		}
		project.Layout = "builtin"
		return project, nil
	}
	if err := gitsource.RequireGit(); err != nil {
		return meta.Project{}, err
	}
	source, err := layout.Resolve(opts.layout, opts.ref)
	if err != nil {
		return meta.Project{}, err
	}
	defer func() { _ = source.Cleanup() }()
	return layout.Record(root, source)
}

// projectName derives the project name from the module path's last segment.
func projectName(module string) string {
	if _, last, ok := strings.CutLast(module, "/"); ok {
		return last
	}
	return module
}

// scanApps walks app/<layer>/* for every supported layer and builds one app
// entry per directory: port from the layer's address in configs/config.yaml
// (defaults 9000 service/admin, 8080 interface), image from the Compose
// fragment or the module-last-segment fallback.
func scanApps(root, module string) ([]meta.App, error) {
	var apps []meta.App
	for _, layer := range apppath.Layers() {
		layerDir := filepath.Join(root, "app", layer)
		entries, err := os.ReadDir(layerDir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read %s: %v", layerDir, err)
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !naming.ValidName(name) {
				return nil, fmt.Errorf("app directory %q is not a valid application name; move or rename it (must match %s)", name, naming.NamePattern)
			}
			app := meta.App{
				Name:  name,
				Layer: layer,
				Port:  defaultPort(layer),
				Image: defaultImage(module, name),
			}
			appDir := filepath.Join(layerDir, name)
			if port, ok := portFromConfig(filepath.Join(appDir, "configs", "config.yaml"), layer); ok {
				app.Port = port
			}
			if image, ok := imageFromCompose(filepath.Join(root, "deploy", "compose", "services", name+".yml")); ok {
				app.Image = image
			}
			apps = append(apps, app)
		}
	}
	slices.SortStableFunc(apps, func(a, b meta.App) int { return strings.Compare(a.Name, b.Name) })
	return apps, nil
}

// defaultPort is the port used when config.yaml does not carry an address
// for the layer: service/admin listens on gRPC 9000, interface on HTTP 8080.
func defaultPort(layer string) int {
	if layer == apppath.Interface {
		return 8080
	}
	return 9000
}

// defaultImage is the image used when the Compose fragment carries no image:
// module-last-segment/name.
func defaultImage(module, name string) string {
	return projectName(module) + "/" + name
}

// portFromConfig reads the layer's listen port from config.yaml: the last
// segment of server.grpc.address / server.http.address. It reports whether
// the file carried an address at all so callers keep the default.
func portFromConfig(path, layer string) (int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	section := "grpc"
	if layer == apppath.Interface {
		section = "http"
	}
	inServer, inSection := false, false
	for line := range strings.SplitSeq(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "server:":
			inServer, inSection = true, false
		case inServer && trimmed == section+":":
			inSection = true
		case inSection && strings.HasPrefix(trimmed, "address:"):
			if port := lastAddressPort(trimmed); port > 0 {
				return port, true
			}
		case trimmed != "" && !strings.HasPrefix(trimmed, " "):
			// Any non-indented key ends the server section.
			inServer, inSection = false, false
		}
	}
	return 0, false
}

// lastAddressPort extracts the port from an `address:` line such as
// `address: "127.0.0.1:9004"` or `address: localhost:9004`, taking the last
// colon segment so IPv6 hosts work too.
func lastAddressPort(line string) int {
	rest := strings.TrimSpace(strings.TrimPrefix(line, "address:"))
	rest = strings.Trim(rest, `"'`)
	if rest == "" {
		return 0
	}
	if i := strings.LastIndex(rest, ":"); i >= 0 {
		rest = rest[i+1:]
	}
	port, err := strconv.Atoi(rest)
	if err != nil {
		return 0
	}
	return port
}

// imageFromCompose reads the image: value of a Compose fragment. It reports
// whether the file existed and declared an image at all.
func imageFromCompose(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if image, ok := strings.CutPrefix(trimmed, "image:"); ok {
			if image = strings.TrimSpace(image); image != "" {
				return strings.Trim(image, `"'`), true
			}
		}
	}
	return "", false
}

// printInitSummary reports what project init registered.
func printInitSummary(w io.Writer, rec meta.Record) {
	_, _ = fmt.Fprintf(w, "Project: %s\n", rec.Project.Name)
	if rec.Project.Layout != "" {
		_, _ = fmt.Fprintf(w, "Layout: %s\n", rec.Project.Layout)
	}
	_, _ = fmt.Fprintf(w, "Apps: %d\n", len(rec.Apps))
	for _, app := range rec.Apps {
		_, _ = fmt.Fprintf(w, "  %s  %s  port %d  image %s\n", app.Name, app.Layer, app.Port, app.Image)
	}
	_, _ = fmt.Fprintf(w, "Metadata: %s\n", meta.FileName)
}
