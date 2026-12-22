package main

import (
	"fmt"
	"io"
	"os"

	"github.com/dxinli/kratos-kit/internal/command/app"
	"github.com/dxinli/kratos-kit/internal/command/blueprint"
	commanddocs "github.com/dxinli/kratos-kit/internal/command/docs"
	"github.com/dxinli/kratos-kit/internal/command/gen"
	"github.com/dxinli/kratos-kit/internal/command/preset"
	"github.com/dxinli/kratos-kit/internal/command/project"
	"github.com/dxinli/kratos-kit/internal/command/skills"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/tool"
	"github.com/spf13/cobra"
)

func main() {
	os.Exit(execute(os.Args[1:], os.Stdout, os.Stderr))
}

// Deps is the single execution seam of the CLI: the external tools a command
// shells out to and the component catalog it reads. Production wires the real
// implementations; tests inject fakes and observe tool calls and component
// lookups without buf, wire or the embedded catalog.
type Deps struct {
	ToolRunner tool.ToolRunner
	Catalog    component.Catalog
}

// NewDeps returns the production dependencies.
func NewDeps() Deps {
	return Deps{
		ToolRunner: tool.NewRunner(),
		Catalog:    &component.EmbeddedCatalog{},
	}
}

// execute runs the CLI and converts an error into a single stderr line and
// exit code 1. It is the seam used by tests to exercise the root command
// without spawning a subprocess.
func execute(args []string, stdout, stderr io.Writer) int {
	return executeWith(args, stdout, stderr, NewDeps())
}

// executeWith runs the CLI with injected dependencies, preserving execute's
// error contract: one stderr line and exit code 1. Tests pass fakes here to
// observe the tool-call sequence a command performs.
func executeWith(args []string, stdout, stderr io.Writer, deps Deps) int {
	root := newRootCmd(deps)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.Execute(); err != nil {
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

// newRootCmd builds the command tree with the given dependencies. Subcommands
// are added here as they are implemented: project new/init, app new and the
// gen generators.
func newRootCmd(deps Deps) *cobra.Command {
	root := &cobra.Command{
		Use:           "kratos-kit",
		Short:         "Generate Kratos project and application skeletons",
		SilenceErrors: true,
	}
	root.AddCommand(project.NewCommand(deps.ToolRunner, deps.Catalog))
	root.AddCommand(preset.NewCommand(deps.Catalog))
	root.AddCommand(blueprint.NewCommand(deps.Catalog))
	root.AddCommand(commanddocs.NewCommand(deps.Catalog))
	root.AddCommand(skills.NewCommand())
	root.AddCommand(app.NewCommand(deps.ToolRunner, deps.Catalog))
	root.AddCommand(gen.NewCommand(deps.ToolRunner, deps.Catalog))
	return root
}
