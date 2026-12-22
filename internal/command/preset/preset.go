// Package preset implements the kratos-kit preset command group: querying
// builtin and external presets with their resolved defaults and rule packs.
package preset

import (
	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/preset/list"
	"github.com/dxinli/kratos-kit/internal/command/preset/show"
	"github.com/dxinli/kratos-kit/internal/component"
)

// NewCommand returns the preset command group with the component catalog
// injected, the seam the root command and tests use.
func NewCommand(catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "preset",
		Short: "Inspect builtin and external presets",
		Long: `Inspect presets: declarative composition inputs describing per-layer
default components and ports, policy defaults, extra capability rule packs,
optional preset apps and a document template.

Preset commands are read-only and non-interactive; they never write project
files or metadata. External presets may be local directories or git URLs.`,
		Example: `  kratos-kit preset list
  kratos-kit preset show default --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(list.NewCommand(catalog))
	cmd.AddCommand(show.NewCommand(catalog))
	return cmd
}
