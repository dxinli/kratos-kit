package main

import (
	"fmt"
	"io"
	"os"

	"github.com/dxinli/kratos-kit/internal/project"
	"github.com/spf13/cobra"
)

func main() {
	os.Exit(execute(os.Args[1:], os.Stdout, os.Stderr))
}

// execute runs the CLI and converts an error into a single stderr line and
// exit code 1. It is the seam used by tests to exercise the root command
// without spawning a subprocess.
func execute(args []string, stdout, stderr io.Writer) int {
	root := newRootCmd(stdout, stderr)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.Execute(); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

// newRootCmd builds the command tree. Subcommands are added here as they are
// implemented: app new, gen data and gen api.
func newRootCmd(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "kratos-kit",
		Short:         "Generate Kratos project and application skeletons",
		SilenceErrors: true,
	}
	root.AddCommand(project.NewCommand(stdout, stderr))
	return root
}
