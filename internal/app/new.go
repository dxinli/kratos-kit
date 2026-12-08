package app

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/naming"
)

const (
	layerService   = "service"
	layerInterface = "interface"
)

// newOptions holds the flags of `app new`.
type newOptions struct {
	service     bool
	iface       bool
	grpcPort    int
	httpPort    int
	imagePrefix string
}

func newNewCommand() *cobra.Command {
	var opts newOptions
	cmd := &cobra.Command{
		Use:   "new <name>",
		Short: "Generate an application skeleton",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runNew(cmd, args[0], opts)
		},
	}
	cmd.Flags().BoolVar(&opts.service, "service", false, "generate a gRPC service application")
	cmd.Flags().BoolVar(&opts.iface, "interface", false, "generate an HTTP interface application (not implemented yet)")
	cmd.Flags().IntVar(&opts.grpcPort, "grpc-port", 9000, "gRPC port for a service application")
	cmd.Flags().IntVar(&opts.httpPort, "http-port", 8080, "HTTP port for an interface application")
	cmd.Flags().StringVar(&opts.imagePrefix, "image-prefix", "", "container image prefix (default: last segment of the module path)")
	return cmd
}

func runNew(cmd *cobra.Command, name string, opts newOptions) error {
	layer, err := selectedLayer(opts)
	if err != nil {
		return err
	}
	if err := validatePortFlags(cmd, layer); err != nil {
		return err
	}
	if layer == layerInterface {
		return fmt.Errorf("interface apps are not implemented yet")
	}
	if !naming.ValidName(name) {
		return fmt.Errorf("invalid app name %q: must match %s", name, naming.NamePattern)
	}

	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %v", err)
	}
	root, err := findProjectRoot(wd)
	if err != nil {
		return err
	}
	module, err := readModule(root)
	if err != nil {
		return err
	}
	if err := checkAvailable(root, name); err != nil {
		return err
	}

	imagePrefix := opts.imagePrefix
	if imagePrefix == "" {
		imagePrefix = moduleImagePrefix(module)
	}
	data := newTemplateData(name, module, layer, imagePrefix, opts.grpcPort, opts.httpPort)

	// generate returns the writer owning the rollback state; ticket #13 keeps it
	// to roll back if the compile-artifact runner fails.
	plan, _, err := generate(templatesFS(), root, data)
	if err != nil {
		return err
	}

	printSummary(cmd.OutOrStdout(), summary{data: data, projectRoot: root, plan: plan})
	return nil
}

func selectedLayer(opts newOptions) (string, error) {
	switch {
	case opts.service && opts.iface:
		return "", fmt.Errorf("--service and --interface are mutually exclusive")
	case opts.service:
		return layerService, nil
	case opts.iface:
		return layerInterface, nil
	default:
		return "", fmt.Errorf("one of --service or --interface is required")
	}
}

func validatePortFlags(cmd *cobra.Command, layer string) error {
	switch layer {
	case layerService:
		if cmd.Flags().Changed("http-port") {
			return fmt.Errorf("--http-port is only valid with --interface")
		}
	case layerInterface:
		if cmd.Flags().Changed("grpc-port") {
			return fmt.Errorf("--grpc-port is only valid with --service")
		}
	}
	return nil
}
