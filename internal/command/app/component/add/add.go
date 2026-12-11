package add

import (
	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/component/install"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// NewCommand returns the kratos-kit app component add command wired to the
// production tool runner and component catalog.
func NewCommand() *cobra.Command {
	return NewCommandWith(tool.NewRunner(), &component.EmbeddedCatalog{})
}

// componentAddOptions carries the write flags of app component add.
type componentAddOptions struct {
	adopt  bool
	dryRun bool
	check  bool
}

// NewCommandWith returns the app component add command with injected
// dependencies, the seam the app component group and tests use.
func NewCommandWith(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	var opts componentAddOptions
	cmd := &cobra.Command{
		Use:   "add <app> <component>...",
		Short: "Install components into an application",
		Long: `Install one or more components into the named application: the
component's owned files, the shared conf.proto import and fields, config.yaml
data, the data.go / wire.go assembly seams and the go.mod entries.

Requires edges are resolved and installed automatically (sqlc brings
postgres). A component already complete in the app is a no-op, so repeated
installs are idempotent.

--adopt registers component files that already exist without rewriting
them; --dry-run prints the plan without writing; --check verifies the
installed state without writing.`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runComponentAdd(cmd, args[0], args[1:], opts, runner, catalog)
		},
	}
	cmd.Flags().BoolVar(&opts.adopt, "adopt", false, "register existing component files and fill assembly seams without rewriting them")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "print what would be written without writing")
	cmd.Flags().BoolVar(&opts.check, "check", false, "verify the installed state without writing; exit non-zero on drift")
	return cmd
}

// runComponentAdd installs the named components into the named app through the
// install engine, which renders, snapshots, writes, regenerates compile
// artifacts and writes metadata last, rolling the whole run back on failure.
func runComponentAdd(cmd *cobra.Command, appName string, names []string, opts componentAddOptions, runner tool.ToolRunner, catalog component.Catalog) error {
	root, app, err := meta.LoadApp(appName)
	if err != nil {
		return err
	}
	return install.Run(install.Options{
		ProjectRoot: root,
		App:         *app,
		Names:       names,
		Catalog:     catalog,
		Runner:      runner,
		Stdout:      cmd.OutOrStdout(),
		Err:         cmd.ErrOrStderr(),
		Adopt:       opts.adopt,
		DryRun:      opts.dryRun,
		Check:       opts.check,
	})
}
