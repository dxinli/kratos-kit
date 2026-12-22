// Package show implements kratos-kit preset show.
package show

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/preset/internal/presetcmd"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/jsonout"
	"github.com/dxinli/kratos-kit/internal/preset"
)

type showOptions struct {
	presetRef  string
	jsonOutput bool
}

// NewCommand returns the kratos-kit preset show command with the component
// catalog injected.
func NewCommand(catalog component.Catalog) *cobra.Command {
	var opts showOptions
	cmd := &cobra.Command{
		Use:   "show <ref>",
		Short: "Show a resolved preset",
		Long: `Resolve and show one preset: a builtin name, an external local directory
containing preset.toml (relative to the current directory), or a git URL.
Inheritance through "extends" is resolved and merged, and potential rule packs
are derived from profile components, layers and extra_packs.

--preset-ref pins a ref only for git URL presets and is rejected for builtin
names and local paths. External git URLs are cloned into a temporary directory
and removed before exit. The command is read-only and writes no project files.

--json prints the merged manifest plus source, extends_chain and packs. Failures
print the unified {"ok":false,"error":{...}} object and exit non-zero.`,
		Example: `  kratos-kit preset show default
  kratos-kit preset show ./presets/company --json
  kratos-kit preset show https://example.com/presets.git --preset-ref main --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runShow(args[0], opts, catalog, cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&opts.presetRef, "preset-ref", "", "git ref for a git URL preset (not supported for builtin names or local paths)")
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the resolved preset as JSON")
	return cmd
}

type showOutput struct {
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	Source       preset.Source      `json:"source"`
	Extends      *string            `json:"extends"`
	ExtendsChain []string           `json:"extends_chain"`
	Profiles     presetcmd.Profiles `json:"profiles"`
	Apps         []preset.App       `json:"apps"`
	ExtraPacks   []string           `json:"extra_packs"`
	Policies     map[string]any     `json:"policies"`
	DocTemplate  *string            `json:"doc_template"`
	Packs        []string           `json:"packs"`
}

func runShow(ref string, opts showOptions, catalog component.Catalog, stdout io.Writer) error {
	result, err := preset.Resolve(ref, opts.presetRef, catalog)
	if err != nil {
		if opts.jsonOutput {
			if werr := presetcmd.WriteFailure(stdout, err); werr != nil {
				return werr
			}
		}
		return err
	}
	defer func() { _ = result.Close() }()

	if opts.jsonOutput {
		return jsonout.Encode(stdout, buildOutput(result))
	}
	printHuman(stdout, result)
	return nil
}

func buildOutput(result *preset.Result) showOutput {
	var extends *string
	if result.Extends != "" {
		value := result.Extends
		extends = &value
	}
	var docTemplate *string
	if result.DocTemplate != "" {
		value := result.DocTemplate
		docTemplate = &value
	}
	chain := result.ExtendsChain
	if chain == nil {
		chain = []string{}
	}
	apps := result.Apps
	if apps == nil {
		apps = []preset.App{}
	}
	extra := result.ExtraPacks
	if extra == nil {
		extra = []string{}
	}
	policies := result.Policies
	if policies == nil {
		policies = map[string]any{}
	}
	packs := result.Packs
	if packs == nil {
		packs = []string{}
	}
	return showOutput{
		Name:         result.Name,
		Description:  result.Description,
		Source:       result.Source,
		Extends:      extends,
		ExtendsChain: chain,
		Profiles:     presetcmd.NewProfiles(result.Definition),
		Apps:         apps,
		ExtraPacks:   extra,
		Policies:     policies,
		DocTemplate:  docTemplate,
		Packs:        packs,
	}
}

func printHuman(w io.Writer, result *preset.Result) {
	output := buildOutput(result)
	_, _ = fmt.Fprintf(w, "Name: %s\n", output.Name)
	_, _ = fmt.Fprintf(w, "Description: %s\n", output.Description)
	_, _ = fmt.Fprintf(w, "Source: %s\n", output.Source.Describe())
	if output.Extends != nil && *output.Extends != "" {
		_, _ = fmt.Fprintf(w, "Extends: %s\n", *output.Extends)
	} else {
		_, _ = fmt.Fprintln(w, "Extends: -")
	}
	if len(output.ExtendsChain) > 0 {
		_, _ = fmt.Fprintf(w, "Extends chain: %s\n", strings.Join(output.ExtendsChain, " -> "))
	}
	_, _ = fmt.Fprintln(w, "Profiles:")
	for _, entry := range []struct {
		layer string
		p     preset.Profile
	}{
		{"service", output.Profiles.Service},
		{"admin", output.Profiles.Admin},
		{"interface", output.Profiles.Interface},
	} {
		components := "-"
		if len(entry.p.Components) > 0 {
			components = strings.Join(entry.p.Components, ", ")
		}
		_, _ = fmt.Fprintf(w, "  %s: port %d, components %s\n", entry.layer, entry.p.Port, components)
	}
	if len(output.ExtraPacks) > 0 {
		_, _ = fmt.Fprintf(w, "Extra packs: %s\n", strings.Join(output.ExtraPacks, ", "))
	} else {
		_, _ = fmt.Fprintln(w, "Extra packs: -")
	}
	if len(output.Packs) > 0 {
		_, _ = fmt.Fprintf(w, "Packs: %s\n", strings.Join(output.Packs, ", "))
	} else {
		_, _ = fmt.Fprintln(w, "Packs: -")
	}
	if len(output.Policies) > 0 {
		_, _ = fmt.Fprintln(w, "Policies:")
		keys := make([]string, 0, len(output.Policies))
		for key := range output.Policies {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			_, _ = fmt.Fprintf(w, "  %s = %s\n", key, policyValue(output.Policies[key]))
		}
	} else {
		_, _ = fmt.Fprintln(w, "Policies: -")
	}
	if len(output.Apps) > 0 {
		_, _ = fmt.Fprintln(w, "Apps:")
		for _, app := range output.Apps {
			components := "-"
			if len(app.Components) > 0 {
				components = strings.Join(app.Components, ", ")
			}
			depends := "-"
			if len(app.DependsOn) > 0 {
				depends = strings.Join(app.DependsOn, ", ")
			}
			_, _ = fmt.Fprintf(w, "  %s: layer %s, port %d, components %s, depends_on %s\n", app.Name, app.Layer, app.Port, components, depends)
			if app.Responsibility != "" {
				_, _ = fmt.Fprintf(w, "    responsibility: %s\n", app.Responsibility)
			}
		}
	} else {
		_, _ = fmt.Fprintln(w, "Apps: -")
	}
	if output.DocTemplate != nil && *output.DocTemplate != "" {
		_, _ = fmt.Fprintf(w, "Doc template: %s\n", *output.DocTemplate)
	} else {
		_, _ = fmt.Fprintln(w, "Doc template: builtin")
	}
}

func policyValue(value any) string {
	switch typed := value.(type) {
	case string:
		return fmt.Sprintf("%q", typed)
	default:
		return fmt.Sprintf("%v", typed)
	}
}
