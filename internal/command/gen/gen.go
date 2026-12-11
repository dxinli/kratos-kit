// Package gen implements the kratos-kit gen command group: the data and API
// layer generators that run after app new and the component installs.
package gen

import (
	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/gen/api"
	"github.com/dxinli/kratos-kit/internal/command/gen/data"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// NewCommand returns the kratos-kit gen command group wired to the production
// tool runner and component catalog.
func NewCommand() *cobra.Command {
	return NewCommandWith(tool.NewRunner(), &component.EmbeddedCatalog{})
}

// NewCommandWith returns the gen command group with injected dependencies,
// the seam the root command and tests use to observe tool calls and catalog
// lookups.
func NewCommandWith(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gen",
		Short: "Generate data and API layer code",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(data.NewCommandWith(runner, catalog))
	cmd.AddCommand(api.NewCommandWith(runner))
	return cmd
}
