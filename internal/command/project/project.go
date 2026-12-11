// Package project implements the kratos-kit project command group: creating a
// project skeleton and registering an existing project.
package project

import (
	"github.com/spf13/cobra"

	projectinit "github.com/dxinli/kratos-kit/internal/command/project/init"
	projectnew "github.com/dxinli/kratos-kit/internal/command/project/new"
)

// NewCommand returns the kratos-kit project command group.
func NewCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Create and register projects",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(projectnew.NewCommand())
	cmd.AddCommand(projectinit.NewCommand())
	return cmd
}
