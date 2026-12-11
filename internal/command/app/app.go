// Package app implements the kratos-kit app command group: application
// skeletons, the app registry listing and component management.
package app

import (
	"github.com/spf13/cobra"

	appcomponent "github.com/dxinli/kratos-kit/internal/command/app/component"
	applist "github.com/dxinli/kratos-kit/internal/command/app/list"
	appnew "github.com/dxinli/kratos-kit/internal/command/app/new"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// NewCommand returns the kratos-kit app command group wired to the production
// tool runner and component catalog.
func NewCommand() *cobra.Command {
	return NewCommandWith(tool.NewRunner(), &component.EmbeddedCatalog{})
}

// NewCommandWith returns the app command group with injected dependencies,
// the seams the root command and tests use to observe tool calls and
// component lookups.
func NewCommandWith(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: "Generate application skeletons",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(appnew.NewCommandWith(runner))
	cmd.AddCommand(applist.NewCommandWith(catalog))
	cmd.AddCommand(appcomponent.NewCommandWith(runner, catalog))
	return cmd
}
