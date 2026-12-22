// Package install implements kratos-kit skills install.
package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/skill"
)

type options struct {
	scope      string
	agent      string
	dir        string
	force      bool
	dryRun     bool
	jsonOutput bool
}

// NewCommand returns the kratos-kit skills install command.
func NewCommand() *cobra.Command {
	opts := options{scope: skill.ScopeGlobal, agent: skill.AgentAll}
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install the init-project skill and /init-project command",
		Long: `Install the kit-owned init-project skill assets into an agent root.

Scopes: --scope global (default) installs under $HOME and works before a
project exists; --scope workspace installs under the nearest project root
(kratos-kit.toml or go.mod found upward) or an explicit --dir <workspace-root>.

Agents: --agent all (default) installs both targets; claude installs
<root>/.claude/skills/init-project/ (SKILL.md and references) plus
<root>/.claude/commands/init-project.md; agents installs the portable fallback
<root>/.agents/skills/init-project/. Each agent root keeps a
.kratos-kit-manifest.json recording kit-owned relative paths and sha256 content
hashes.

Reinstalling is idempotent and only rewrites manifest-owned files whose content
changed, removes manifest-recorded files no longer shipped, and never touches
other files in those directories or any project metadata, docs or AGENTS.md.
An existing target path that is not in the manifest and is non-empty stops with
install_conflict; inspect it and rerun with --force to claim and overwrite it.

--dry-run prints the create/update/remove/unchanged plan without creating
directories, manifests or files. --json prints the stable result object
{ok, scope, agent, roots, files, manifest}, or a unified
{"ok":false,"error":{code,message,details?}} object on failure, and exits
non-zero.`,
		Example: `  kratos-kit skills install --dry-run
  kratos-kit skills install --scope global --agent all --json
  kratos-kit skills install --scope workspace --dir . --agent agents
  kratos-kit skills install --scope workspace --agent claude --force --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			stdout := cmd.OutOrStdout()
			result, err := skill.Install(skill.Options{
				Scope:  opts.scope,
				Agent:  opts.agent,
				Dir:    opts.dir,
				Force:  opts.force,
				DryRun: opts.dryRun,
			})
			if err != nil {
				if opts.jsonOutput {
					if werr := writeFailure(stdout, err); werr != nil {
						return werr
					}
				}
				return err
			}
			if opts.jsonOutput {
				return encode(stdout, result)
			}
			printHuman(stdout, opts.dryRun, result)
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.scope, "scope", skill.ScopeGlobal, "install scope: global ($HOME) or workspace (project root or --dir)")
	cmd.Flags().StringVar(&opts.agent, "agent", skill.AgentAll, "agent target: claude, agents or all")
	cmd.Flags().StringVar(&opts.dir, "dir", "", "workspace root for --scope workspace (default: nearest kratos-kit.toml or go.mod upward)")
	cmd.Flags().BoolVar(&opts.force, "force", false, "claim and overwrite existing unmanaged target files")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "print the plan without creating or writing any files")
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the result or plan as JSON")
	return cmd
}

func printHuman(w io.Writer, dryRun bool, result *skill.Result) {
	if dryRun {
		_, _ = fmt.Fprintln(w, "Dry run: no files written.")
	} else {
		_, _ = fmt.Fprintln(w, "Installed skill assets.")
	}
	for _, root := range result.Roots {
		_, _ = fmt.Fprintf(w, "Root %s: %s\n", root.Agent, root.Root)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ACTION\tPATH")
	counts := map[string]int{}
	for _, file := range result.Files {
		_, _ = fmt.Fprintf(tw, "%s\t%s\n", file.Action, file.Path)
		counts[file.Action]++
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintf(w, "%d create, %d update, %d remove, %d unchanged\n",
		counts[skill.ActionCreate], counts[skill.ActionUpdate], counts[skill.ActionRemove], counts[skill.ActionUnchanged])
	_, _ = fmt.Fprintf(w, "Manifest: %s\n", strings.Join(result.Manifest, ", "))
}

type errorDetail struct {
	Path    string `json:"path,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

type errorBody struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Details []errorDetail `json:"details,omitempty"`
}

type failureEnvelope struct {
	OK    bool      `json:"ok"`
	Error errorBody `json:"error"`
}

func writeFailure(w io.Writer, err error) error {
	body := errorBody{Code: "install_failed", Message: err.Error()}
	if target, ok := errors.AsType[*skill.Error](err); ok {
		if target.Code != "" {
			body.Code = target.Code
		}
		if target.Message != "" {
			body.Message = target.Message
		}
		for _, detail := range target.Details {
			body.Details = append(body.Details, errorDetail{
				Path:    detail.Path,
				Code:    detail.Code,
				Message: detail.Message,
			})
		}
	}
	return encode(w, failureEnvelope{OK: false, Error: body})
}

func encode(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	return nil
}
