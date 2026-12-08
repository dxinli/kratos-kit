// Package app implements the kratos-kit app command group and the app new
// application skeleton generator.
package app

import "github.com/spf13/cobra"

// NewCommand returns the kratos-kit app command group wired to the production
// compile-artifact runner.
func NewCommand() *cobra.Command {
	return newAppCommand(newExecRunner())
}

// newAppCommand is the same-package test seam: tests inject a fake Runner to
// observe the compile-artifact contract without buf or wire.
func newAppCommand(runner Runner) *cobra.Command {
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
