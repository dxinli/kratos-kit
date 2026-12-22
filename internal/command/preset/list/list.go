// Package list implements kratos-kit preset list.
package list

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/preset/internal/presetcmd"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/jsonout"
	"github.com/dxinli/kratos-kit/internal/preset"
)

type listOptions struct {
	jsonOutput bool
}

// NewCommand returns the kratos-kit preset list command with the component
// catalog injected.
func NewCommand(catalog component.Catalog) *cobra.Command {
	var opts listOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List builtin presets",
		Long: `List the builtin presets sorted by name with their description and
inheritance parent.

The command is read-only: it never scans the current directory and creates no
files. External presets are inspected explicitly with "kratos-kit preset show".

--json prints a stable array with name, description, source, extends,
extra_packs and brief profiles (port and components).`,
		Example: `  kratos-kit preset list
  kratos-kit preset list --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runList(opts, catalog, cmd.OutOrStdout())
		},
	}
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the presets as a JSON array")
	return cmd
}

type listEntry struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Source      preset.Source      `json:"source"`
	Extends     *string            `json:"extends"`
	ExtraPacks  []string           `json:"extra_packs"`
	Profiles    presetcmd.Profiles `json:"profiles"`
}

func runList(opts listOptions, catalog component.Catalog, stdout io.Writer) error {
	results, err := preset.ListBuiltins(catalog)
	if err != nil {
		if opts.jsonOutput {
			if werr := presetcmd.WriteFailure(stdout, err); werr != nil {
				return werr
			}
		}
		return err
	}
	entries := make([]listEntry, 0, len(results))
	for _, res := range results {
		var extends *string
		if res.Extends != "" {
			value := res.Extends
			extends = &value
		}
		extra := res.ExtraPacks
		if extra == nil {
			extra = []string{}
		}
		entries = append(entries, listEntry{
			Name:        res.Name,
			Description: res.Description,
			Source:      res.Source,
			Extends:     extends,
			ExtraPacks:  extra,
			Profiles:    presetcmd.NewProfiles(res.Definition),
		})
	}
	if opts.jsonOutput {
		return jsonout.Encode(stdout, entries)
	}
	printTable(stdout, entries)
	return nil
}

func printTable(w io.Writer, entries []listEntry) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tDESCRIPTION\tEXTENDS")
	for _, entry := range entries {
		extends := "-"
		if entry.Extends != nil && *entry.Extends != "" {
			extends = *entry.Extends
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", entry.Name, strings.ReplaceAll(entry.Description, "\t", " "), extends)
	}
	_ = tw.Flush()
}
