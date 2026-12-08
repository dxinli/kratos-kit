// Package app implements the kratos-kit app command group and the app new
// application skeleton generator.
package app

import "github.com/spf13/cobra"

// NewCommand returns the kratos-kit app command group.
func NewCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: "Generate application skeletons",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newNewCommand())
	return cmd
}
