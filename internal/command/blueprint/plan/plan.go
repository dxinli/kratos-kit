// Package plan implements kratos-kit blueprint plan.
package plan

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/blueprint"
	"github.com/dxinli/kratos-kit/internal/command/blueprint/internal/blueprintcmd"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/jsonout"
)

type options struct {
	preset     string
	presetRef  string
	adrDir     string
	projectDir string
	jsonOutput bool
}

// NewCommand returns the kratos-kit blueprint plan command with the component
// catalog injected.
func NewCommand(catalog component.Catalog) *cobra.Command {
	var opts options
	cmd := &cobra.Command{
		Use:   "plan [<path>]",
		Short: "Preview the deterministic plan for a blueprint",
		Long: `Validate a blueprint with the same complete rules as "blueprint validate"
and expand it into a deterministic step plan. The plan contains only existing
atomic capabilities: app creation (app new), component installation (app
component add, with components ordered by the component catalog DAG closure),
and initial documentation rendering (docs render). Blueprints do not declare
tables, migrations or protos, so gen data/proto/api are not part of the plan.

Steps are ordered by layer (service, admin, interface), then app name; component
steps follow in the same app order; docs:render is last. Step IDs are
app:<name>, components:<name>, and docs:render.

Without project context every step has status pending. If --project <dir> is
given or kratos-kit.toml is found searching upward from the current directory,
project metadata is read (never written) and steps are marked pending or
satisfied: an app is satisfied when metadata matches name/layer/port, a
component step when its closure components are registered for that app, and
docs:render when every managed output file exists.

--json prints the stable plan object with ok/blueprint/preset/project/packs/
steps/warnings, or the same failure object as blueprint validate with
{"ok":false,"path":...,"errors":[...]} and exits non-zero without printing a
partial plan. The command never writes files or metadata.`,
		Example: `  kratos-kit blueprint plan
  kratos-kit blueprint plan blueprint.toml --json
  kratos-kit blueprint plan blueprint.toml --project ./demo --preset default --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			path := ""
			if len(args) == 1 {
				path = args[0]
			}
			return run(path, opts, catalog, cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&opts.preset, "preset", "", "confirm or supply the preset reference (builtin name, local path or git URL)")
	cmd.Flags().StringVar(&opts.presetRef, "preset-ref", "", "git ref for a git URL preset")
	cmd.Flags().StringVar(&opts.adrDir, "adr-dir", "", "directory containing ADR files (default: project or blueprint docs/adr)")
	cmd.Flags().StringVar(&opts.projectDir, "project", "", "project directory whose kratos-kit.toml determines pending/satisfied status")
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the plan as JSON")
	return cmd
}

func run(path string, opts options, catalog component.Catalog, stdout io.Writer) error {
	plan, err := blueprint.Plan(blueprint.Options{
		Path:       path,
		Preset:     opts.preset,
		PresetRef:  opts.presetRef,
		ADRDir:     opts.adrDir,
		ProjectDir: opts.projectDir,
		Catalog:    catalog,
	})
	if err != nil {
		if opts.jsonOutput {
			if werr := blueprintcmd.WriteFailure(stdout, fallbackPath(path), err); werr != nil {
				return werr
			}
		}
		return err
	}
	if opts.jsonOutput {
		return jsonout.Encode(stdout, plan)
	}
	printHuman(stdout, plan)
	return nil
}

func fallbackPath(path string) string {
	if path == "" {
		return "blueprint.toml"
	}
	return path
}

func printHuman(w io.Writer, plan *blueprint.PlanResult) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tKIND\tSTATUS\tSUMMARY")
	for _, step := range plan.Steps {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", step.ID, step.Kind, step.Status, stepSummary(step))
	}
	_ = tw.Flush()
}

func stepSummary(step blueprint.Step) string {
	components := "-"
	if len(step.Components) > 0 {
		components = strings.Join(step.Components, ", ")
	}
	switch step.Kind {
	case "app_new":
		return fmt.Sprintf("%s, port %d, components %s", step.Layer, step.Port, components)
	case "component_add":
		return fmt.Sprintf("components %s", components)
	case "docs_render":
		return fmt.Sprintf("files %s", strings.Join(step.Files, ", "))
	default:
		return ""
	}
}
