// Package app implements the kratos-kit app command group and the app new
// application skeleton generator.
package app

import (
	"github.com/spf13/cobra"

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
	return newAppCommand(runner, catalog)
}

// newAppCommand is the same-package test seam: tests inject fakes to observe
// the tool-call and component-lookup contracts without real buf, wire, sqlc
// or the embedded catalog.
func newAppCommand(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: "Generate application skeletons",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newNewCommand(runner))
	cmd.AddCommand(newListCommand(catalog))
	cmd.AddCommand(newComponentCommand(runner, catalog))
	return cmd
}
