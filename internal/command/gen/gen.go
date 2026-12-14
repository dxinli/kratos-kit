// Package gen implements the kratos-kit gen command group: the data, proto
// contract and API layer generators that run after app new and the component
// installs.
package gen

import (
	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/gen/api"
	"github.com/dxinli/kratos-kit/internal/command/gen/data"
	"github.com/dxinli/kratos-kit/internal/command/gen/proto"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// NewCommand returns the gen command group with injected dependencies,
// the seam the root command and tests use to observe tool calls and catalog
// lookups.
func NewCommand(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gen",
		Short: "Generate data and API layer code",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(data.NewCommand(runner, catalog))
	cmd.AddCommand(proto.NewCommand())
	cmd.AddCommand(api.NewCommand(runner))
	return cmd
}
