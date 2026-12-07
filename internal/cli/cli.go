package cli

import (
	"fmt"
	"io"

	"github.com/dxinli/kratos-kit/code-gen"
	"github.com/spf13/cobra"
)

// Execute runs the CLI with the given arguments. It is the single seam used by
// tests: behavior is observed through the arguments, stdout, stderr and exit
// code, never through internal functions.
func Execute(args []string, stdout, stderr io.Writer) int {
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

func newRootCmd(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "kratos-kit",
		Short:         "Generate Kratos project and application skeletons",
		SilenceErrors: true,
	}
	codegen.Register(root, stdout, stderr)
	return root
}
