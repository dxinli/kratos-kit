// Package app implements the kratos-kit app command group and the app new
// application skeleton generator.
package app

import (
	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/tool"
)

// NewCommand returns the kratos-kit app command group wired to the production
// tool runner.
func NewCommand() *cobra.Command {
	return NewCommandWith(tool.NewRunner())
}

// NewCommandWith returns the app command group with an injected tool runner,
// the seam the root command and tests use to observe tool calls.
func NewCommandWith(runner tool.ToolRunner) *cobra.Command {
	return newAppCommand(runner)
}

// newAppCommand is the same-package test seam: tests inject a fake ToolRunner
// to observe the tool-call contract without real buf, wire or sqlc.
func newAppCommand(runner tool.ToolRunner) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: "Generate application skeletons",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newNewCommand(runner))
	return cmd
}
