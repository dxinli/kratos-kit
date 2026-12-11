// Package component implements the kratos-kit app component command group:
// listing the catalog or an app's installed components, and installing
// components into an application.
package component

import (
	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/app/component/add"
	"github.com/dxinli/kratos-kit/internal/command/app/component/list"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// NewCommand returns the app component command group with injected
// dependencies, the seam the app group and tests use.
func NewCommand(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "component",
		Short: "Manage application components",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(list.NewCommand(catalog))
	cmd.AddCommand(add.NewCommand(runner, catalog))
	return cmd
}
