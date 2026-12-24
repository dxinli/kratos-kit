// Package skills implements the kratos-kit skills command group: installing
// the kit-owned init-project skill and slash command for agents.
package skills

import (
	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/skills/install"
)

// NewCommand returns the kratos-kit skills command group.
func NewCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "Install kratos-kit skill assets for agents",
		Long: `Install the kit-owned init-project skill assets, references and the
Claude Code /init-project slash command. Installations are non-interactive,
idempotent and manifest-owned: only files recorded in the per-agent
.kratos-kit-manifest.json are created, updated or removed.`,
		Example: `  kratos-kit skills install --dry-run
  kratos-kit skills install --agent agents --json
  kratos-kit skills install --scope global --agent all --json
  kratos-kit skills install --dir . --agent claude`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(install.NewCommand())
	return cmd
}
