// Package validate implements kratos-kit blueprint validate.
package validate

import (
	"fmt"
	"io"
	"strings"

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
	jsonOutput bool
}

// NewCommand returns the kratos-kit blueprint validate command with the
// component catalog injected.
func NewCommand(catalog component.Catalog) *cobra.Command {
	var opts options
	cmd := &cobra.Command{
		Use:   "validate [<path>]",
		Short: "Validate a blueprint",
		Long: `Validate a blueprint file without writing anything. The path defaults to
blueprint.toml in the current directory, or the project root when invoked
inside a project. A missing blueprint fails with error code blueprint_not_found.

Validation checks schema=1, known keys and field types, required fields,
global name uniqueness across app/frontend/external_system, unique
data_ownership subjects, preset resolution (builtin name, local directory or
git URL), layer and port rules with global port uniqueness, component existence,
layer applicability and DAG closure, depends_on direction and cycles,
external_deps and frontend references, data ownership owners, ADR references
(4-digit id or id-slug file in the ADR directory), and [policies] overrides
against the resolved preset. All independent errors are collected and sorted
by field path.

--preset confirms the blueprint preset or supplies it when the blueprint omits
it; conflicting resolutions fail. --preset-ref pins a git URL preset only.
--adr-dir overrides the default ADR directory (project root docs/adr preferred,
then the blueprint directory docs/adr).

--json prints the stable success object with ok/path/preset/packs/apps/
frontends/external_systems/warnings, or on failure prints
{"ok":false,"path":...,"errors":[{"path":...,"code":...,"message":...}]}
and exits non-zero. Errors include schema_invalid, unknown_field,
duplicate_name, invalid_layer, unknown_component, component_layer_mismatch,
dependency_cycle, dangling_reference, port_conflict, invalid_adr_reference,
invalid_policy_override, preset_not_found and invalid_preset.`,
		Example: `  kratos-kit blueprint validate
  kratos-kit blueprint validate blueprint.toml --preset default --json
  kratos-kit blueprint validate ./blueprint.toml --adr-dir ./docs/adr --json`,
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
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the validation result as JSON")
	return cmd
}

type appOutput struct {
	Name       string   `json:"name"`
	Layer      string   `json:"layer"`
	Port       int      `json:"port"`
	Components []string `json:"components"`
}

type successOutput struct {
	OK              bool                 `json:"ok"`
	Path            string               `json:"path"`
	Preset          blueprint.PresetInfo `json:"preset"`
	Packs           []string             `json:"packs"`
	Apps            []appOutput          `json:"apps"`
	Frontends       int                  `json:"frontends"`
	ExternalSystems int                  `json:"external_systems"`
	Warnings        []string             `json:"warnings"`
}

func run(path string, opts options, catalog component.Catalog, stdout io.Writer) error {
	result, err := blueprint.Validate(blueprint.Options{
		Path:      path,
		Preset:    opts.preset,
		PresetRef: opts.presetRef,
		ADRDir:    opts.adrDir,
		Catalog:   catalog,
	})
	if err != nil {
		if opts.jsonOutput {
			if werr := blueprintcmd.WriteFailure(stdout, fallbackPath(path), err); werr != nil {
				return werr
			}
		}
		return err
	}
	defer func() { _ = result.Close() }()

	if opts.jsonOutput {
		apps := make([]appOutput, 0, len(result.Apps))
		for _, app := range result.Apps {
			components := app.Components
			if components == nil {
				components = []string{}
			}
			apps = append(apps, appOutput{
				Name:       app.Name,
				Layer:      app.Layer,
				Port:       app.Port,
				Components: components,
			})
		}
		packs := result.Packs
		if packs == nil {
			packs = []string{}
		}
		warnings := result.Warnings
		if warnings == nil {
			warnings = []string{}
		}
		return jsonout.Encode(stdout, successOutput{
			OK:              true,
			Path:            result.Path,
			Preset:          result.Info(),
			Packs:           packs,
			Apps:            apps,
			Frontends:       len(result.Frontends),
			ExternalSystems: len(result.ExternalSystems),
			Warnings:        warnings,
		})
	}
	printHuman(stdout, result)
	return nil
}

func fallbackPath(path string) string {
	if path == "" {
		return "blueprint.toml"
	}
	return path
}

func printHuman(w io.Writer, result *blueprint.Result) {
	packs := "-"
	if len(result.Packs) > 0 {
		packs = strings.Join(result.Packs, ", ")
	}
	presetName := ""
	if result.Preset != nil {
		presetName = result.Preset.Name
	}
	_, _ = fmt.Fprintf(w, "%s: valid; preset %s; apps %d, frontends %d, external systems %d; packs: %s\n",
		result.Path, presetName, len(result.Apps), len(result.Frontends), len(result.ExternalSystems), packs)
}
