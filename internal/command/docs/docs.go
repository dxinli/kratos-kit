// Package docs implements the kratos-kit docs command group: rendering
// managed consumer documentation and (in later work) read-only doc checks.
package docs

import (
	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/docs/check"
	"github.com/dxinli/kratos-kit/internal/command/docs/render"
	"github.com/dxinli/kratos-kit/internal/component"
)

// NewCommand returns the docs command group with the component catalog
// injected, the seam the root command and tests use.
func NewCommand(catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "docs",
		Short: "Render managed documentation and check ADR frontmatter",
		Long: `Render finished consumer documentation from the project metadata, the
resolved preset and the optional consumer-owned blueprint.

Documentation rendering is explicit and non-interactive. The command never
reads or overwrites consumer custom docs and only writes the managed render
outputs; existing files are skipped unless --force is given.`,
		Example: `  kratos-kit docs render --dry-run
  kratos-kit docs render --json
  kratos-kit docs render --preset default --force
  kratos-kit docs check --adr --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(render.NewCommand(catalog))
	cmd.AddCommand(check.NewCommand())
	return cmd
}
