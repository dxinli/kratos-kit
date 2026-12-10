package project

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/naming"
)

// initOptions carries the optional identity pins of project init. A local
// --layout is recorded as a project-root-relative path; a git URL is recorded
// with its resolved ref and commit, the same way new records it.
type initOptions struct {
	layout string
	ref    string
}

// newInitCommand returns the kratos-kit project init command.
func newInitCommand() *cobra.Command {
	var opts initOptions
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Register an existing project in kratos-kit.toml",
		Long: `Scan an existing project (go.mod, app/**, configs/config.yaml, Compose
fragments) and write the project registry kratos-kit.toml.

Kit writes the registry; humans and agents read it. Components are left
empty: use "kratos-kit app component add --adopt" to register existing
component installations afterwards.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runInit(opts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&opts.layout, "layout", "", "layout source: local path (relative to project root) or git URL")
	cmd.Flags().StringVar(&opts.ref, "ref", "", "git ref for a remote layout (not supported for local layouts)")
	return cmd
}

// runInit takes over an existing project: it locates the project root by
// walking up from the working directory to the nearest go.mod, infers
// project and app entries from the filesystem, and writes kratos-kit.toml.
// It refuses when a registry already exists, and never modifies code.
func runInit(opts initOptions, stdout, stderr io.Writer) error {
	root, err := gomod.FindProjectRoot(".")
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(meta.ProjectRoot(root)); statErr == nil {
		return fmt.Errorf("%s already exists; project init refuses to overwrite an existing registry (remove it to re-register)", meta.FileName)
	}

	module, err := gomod.Module(root)
	if err != nil {
		return err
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

// initProject builds the project entry: name from the module's last segment,
// layout/ref/commit only when the user pinned them. Git URLs resolve through
// the same machinery new uses; a local path is stored relative to the project
// root with forward slashes.
func initProject(root string, module string, opts initOptions) (meta.Project, error) {
	project := meta.Project{Name: projectName(module)}

	if opts.layout == "" {
		return project, nil
	}
	if err := requireGit(); err != nil {
		return meta.Project{}, err
	}
	layout, err := resolveLayout(opts.layout, opts.ref)
	if err != nil {
		return meta.Project{}, err
	}
	if layout.cleanup != nil {
		defer func() { _ = layout.cleanup() }()
	}
	return layoutRecord(root, layout)
}

// layoutRecord turns a resolved layout into metadata fields, shared by new
// (which writes metadata on success) and project init (which pins it).
func layoutRecord(projectRoot string, layout *layout) (meta.Project, error) {
	project := meta.Project{}
	if layout.url != "" {
		commit, err := resolveGitCommit(layout.root)
		if err != nil {
			return meta.Project{}, err
		}
		project.Layout = layout.url
		if layout.ref != "" {
			project.Ref = layout.ref
		}
		project.Commit = commit
		return project, nil
	}
	rel, err := filepath.Rel(projectRoot, layout.root)
	if err != nil {
		return meta.Project{}, fmt.Errorf("layout %s: %v", layout.root, err)
	}
	project.Layout = filepath.ToSlash(rel)
	return project, nil
}

// resolveGitCommit resolves the current commit of a cloned layout so git
// URL registrations are pinned like new registrations are.
func resolveGitCommit(root string) (string, error) {
	out, err := gitOutput(root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", fmt.Errorf("layout does not resolve to a commit: %v", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// projectName derives the project name from the module path's last segment.
func projectName(module string) string {
	if i := strings.LastIndex(module, "/"); i >= 0 {
		return module[i+1:]
	}
	return module
}

// scanApps walks app/service/* and app/interface/* and builds one app entry
// per directory: port from the layer's address in configs/config.yaml
// (defaults 9000 service, 8080 interface), image from the Compose fragment
// or the module-last-segment fallback.
func scanApps(root, module string) ([]meta.App, error) {
	var apps []meta.App
	for _, layer := range []string{"service", "interface"} {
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
	sort.SliceStable(apps, func(i, j int) bool { return apps[i].Name < apps[j].Name })
	return apps, nil
}

// defaultPort is the port used when config.yaml does not carry an address
// for the layer: service listens on gRPC 9000, interface on HTTP 8080.
func defaultPort(layer string) int {
	if layer == "interface" {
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
	if layer == "interface" {
		section = "http"
	}
	inServer, inSection := false, false
	for _, line := range strings.Split(string(data), "\n") {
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
	for _, line := range strings.Split(string(data), "\n") {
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
	fmt.Fprintf(w, "Project: %s\n", rec.Project.Name)
	if rec.Project.Layout != "" {
		fmt.Fprintf(w, "Layout: %s\n", rec.Project.Layout)
	}
	fmt.Fprintf(w, "Apps: %d\n", len(rec.Apps))
	for _, app := range rec.Apps {
		fmt.Fprintf(w, "  %s  %s  port %d  image %s\n", app.Name, app.Layer, app.Port, app.Image)
	}
	fmt.Fprintf(w, "Metadata: %s\n", meta.FileName)
}
