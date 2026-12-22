package new

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/apppath"
	"github.com/dxinli/kratos-kit/internal/command/app/new/internal/templates"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/snapshot"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// newOptions holds the flags of `app new`.
type newOptions struct {
	service     bool
	admin       bool
	iface       bool
	grpcPort    int
	httpPort    int
	imagePrefix string
}

// NewCommand returns the app new command with an injected tool runner, the
// seam the app group and tests use to observe tool calls.
func NewCommand(runner tool.ToolRunner) *cobra.Command {
	var opts newOptions
	cmd := &cobra.Command{
		Use:   "new <name>",
		Short: "Generate an application skeleton",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runNew(cmd, args[0], opts, runner)
		},
	}
	cmd.Flags().BoolVar(&opts.service, "service", false, "generate a gRPC service application")
	cmd.Flags().BoolVar(&opts.admin, "admin", false, "generate a gRPC admin application")
	cmd.Flags().BoolVar(&opts.iface, "interface", false, "generate an HTTP interface application")
	cmd.Flags().IntVar(&opts.grpcPort, "grpc-port", 9000, "gRPC port for a service or admin application")
	cmd.Flags().IntVar(&opts.httpPort, "http-port", 8080, "HTTP port for an interface application")
	cmd.Flags().StringVar(&opts.imagePrefix, "image-prefix", "", "container image prefix (default: last segment of the module path)")
	return cmd
}

// newRunRequest derives the tool runner request for one rendered application.
func newRunRequest(projectRoot string, data templateData) tool.Request {
	return tool.Request{
		ProjectRoot: projectRoot,
		AppDir:      data.paths.AppDir(),
		ConfPath:    data.paths.ConfPath(),
		APIPath:     data.paths.APIPath(),
	}
}

func runNew(cmd *cobra.Command, name string, opts newOptions, runner tool.ToolRunner) error {
	l, err := selectedLayer(opts)
	if err != nil {
		return err
	}
	if err := validatePortFlags(cmd, l); err != nil {
		return err
	}
	if !naming.ValidName(name) {
		return fmt.Errorf("invalid app name %q: must match %s", name, naming.NamePattern)
	}

	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %v", err)
	}
	root, err := gomod.FindProjectRoot(wd)
	if err != nil {
		return err
	}
	module, err := gomod.Module(root)
	if err != nil {
		return err
	}
	// The registry is the project's identity for every app command; app new
	// refuses an unregistered project instead of guessing (read-before-write).
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		return err
	}
	if err := apppath.CheckAvailable(root, name); err != nil {
		return err
	}

	imagePrefix := opts.imagePrefix
	if imagePrefix == "" {
		imagePrefix = moduleImagePrefix(module)
	}
	goVersion, err := readGoVersion(root)
	if err != nil {
		return err
	}
	data := newTemplateData(name, module, l, imagePrefix, opts.grpcPort, opts.httpPort, goVersion)
	req := newRunRequest(root, data)

	// Preflight before writing so a missing tool leaves the project untouched.
	if err := runner.Preflight(req); err != nil {
		return err
	}

	// generate returns the writer owning the rollback state; a later
	// compile-artifact failure rolls back the source tree through it.
	writer, err := generate(templates.FS(), root, data)
	if err != nil {
		return err
	}
	// go.mod / go.sum and metadata are rewritten in place by the baseline
	// dependency merge, tidy and the final registry write, so the snapshot is
	// the rollback authority for them.
	snap := snapshot.Take(root, nil, []string{"go.mod", "go.sum", meta.FileName})
	fail := func(err error) error {
		writer.rollbackRun(req)
		if restoreErr := snap.Restore(); restoreErr != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "rollback: %v\n", restoreErr)
		}
		return err
	}

	if err := ensureBaselineDeps(root); err != nil {
		return fail(err)
	}
	if err := generateArtifacts(runner, req); err != nil {
		return fail(err)
	}

	// Metadata is written last: the registry gains the app entry only once the
	// tree and the compile artifacts are in place, so a failed run leaves the
	// registry untouched.
	rec = registerApp(rec, meta.App{
		Name:  name,
		Layer: string(l),
		Port:  data.port(),
		Image: imagePrefix + "/" + name,
	})
	if err := meta.WriteFile(meta.ProjectRoot(root), rec); err != nil {
		return fail(err)
	}

	printSummary(cmd.OutOrStdout(), summary{
		data:        data,
		projectRoot: root,
		artifacts:   compileArtifacts(root, req, data.Name),
	})
	return nil
}

// generateArtifacts runs the runner's generation steps in dependency order:
// conf first, then the API package, then tidy to resolve the skeleton's new
// dependencies, then wire over both.
func generateArtifacts(runner tool.ToolRunner, req tool.Request) error {
	if err := runner.GenerateConf(req); err != nil {
		return err
	}
	if err := runner.GenerateAPI(req); err != nil {
		return err
	}
	if err := runner.Tidy(req); err != nil {
		return err
	}
	return runner.GenerateWire(req)
}

func selectedLayer(opts newOptions) (layer, error) {
	selected := 0
	if opts.service {
		selected++
	}
	if opts.admin {
		selected++
	}
	if opts.iface {
		selected++
	}
	if selected > 1 {
		return "", fmt.Errorf("--service, --admin, and --interface are mutually exclusive")
	}
	switch {
	case opts.service:
		return layerService, nil
	case opts.admin:
		return layerAdmin, nil
	case opts.iface:
		return layerInterface, nil
	default:
		return "", fmt.Errorf("one of --service, --admin, or --interface is required")
	}
}

// portFlagOtherLayer records, per layer, the port flag that belongs to the
// other layer, so an explicitly passed irrelevant flag can be rejected.
var portFlagOtherLayer = map[layer]struct {
	flag  string
	owner layer
}{
	layerService:   {flag: "http-port", owner: layerInterface},
	layerAdmin:     {flag: "http-port", owner: layerInterface},
	layerInterface: {flag: "grpc-port", owner: layerService},
}

func validatePortFlags(cmd *cobra.Command, l layer) error {
	spec, ok := portFlagOtherLayer[l]
	if !ok {
		return nil
	}
	if cmd.Flags().Changed(spec.flag) {
		return fmt.Errorf("--%s is only valid with --%s", spec.flag, string(spec.owner))
	}
	return nil
}
