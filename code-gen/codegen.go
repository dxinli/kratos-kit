// Package codegen registers the kratos-kit code generation subcommands.
package codegen

import (
	"io"

	newcmd "github.com/dxinli/kratos-kit/code-gen/new"
	"github.com/spf13/cobra"
)

// Register adds the code generation subcommands to root.
func Register(root *cobra.Command, stdout, stderr io.Writer) {
	root.AddCommand(newcmd.Command(stdout, stderr))
}
