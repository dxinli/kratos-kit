// Package blueprint implements the kratos-kit blueprint command group:
// validating consumer-owned blueprints and previewing deterministic plans.
package blueprint

import (
	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/blueprint/plan"
	"github.com/dxinli/kratos-kit/internal/command/blueprint/validate"
	"github.com/dxinli/kratos-kit/internal/component"
)

// NewCommand returns the blueprint command group with the component catalog
// injected, the seam the root command and tests use.
func NewCommand(catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "blueprint",
		Short: "Validate blueprints and preview deterministic plans",
		Long: `Validate a consumer-owned blueprint (default blueprint.toml) and expand it
into a deterministic plan of existing atomic steps: app creation, component
installation through the component catalog DAG, and initial documentation
rendering.

Blueprint commands are read-only and non-interactive: they never write,
modify, or delete blueprint files, ADR files, project files, or metadata.
External git presets are cloned only into temporary directories and cleaned up
before exit.`,
		Example: `  kratos-kit blueprint validate
  kratos-kit blueprint validate blueprint.toml --json
  kratos-kit blueprint plan blueprint.toml --project . --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(validate.NewCommand(catalog))
	cmd.AddCommand(plan.NewCommand(catalog))
	return cmd
}
