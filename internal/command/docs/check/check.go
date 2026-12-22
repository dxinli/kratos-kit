// Package check implements kratos-kit docs check --adr: an explicit, read-only
// check of ADR frontmatter in the project's ADR directory.
package check

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/adr"
	"github.com/dxinli/kratos-kit/internal/command/docs/internal/docscmd"
	"github.com/dxinli/kratos-kit/internal/meta"
)

type options struct {
	adr        bool
	adrDir     string
	jsonOutput bool
}

type issueJSON struct {
	File    string `json:"file"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

type resultJSON struct {
	OK      bool        `json:"ok"`
	Checked int         `json:"checked"`
	Skipped int         `json:"skipped"`
	Errors  []issueJSON `json:"errors"`
}

// NewCommand returns the kratos-kit docs check command.
func NewCommand() *cobra.Command {
	var opts options
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Check ADR frontmatter (opt-in, read-only)",
		Long: `Check ADR frontmatter in an ADR directory. This command is explicit,
read-only and opt-in: pass --adr to run the ADR check. Only formal ADR files
named <4 digits>-<slug>.md with leading YAML frontmatter are checked; README,
_template.md, non-formal names and free-form files without frontmatter are
skipped without error. The ADR body is never checked.

The default directory is <project root>/docs/adr where the project root is
found via the nearest kratos-kit.toml upward; without --adr-dir a missing
metadata file reports metadata_missing. With --adr-dir no project metadata is
required and a missing directory succeeds with zero checked files.

Exit status is non-zero when validation errors are found. --json prints the
stable check result object on validation failures and the unified
{"ok":false,"error":{...}} object for usage or metadata errors.`,
		Example: `  kratos-kit docs check --adr
  kratos-kit docs check --adr --json
  kratos-kit docs check --adr --adr-dir docs/adr --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			stdout := cmd.OutOrStdout()
			if !opts.adr {
				err := docscmd.Fail("invalid_input", "docs check requires --adr; only the ADR frontmatter check is supported")
				if opts.jsonOutput {
					if werr := docscmd.WriteFailure(stdout, err); werr != nil {
						return werr
					}
				}
				return err
			}
			dir, displayDir, err := resolveDir(opts.adrDir)
			if err != nil {
				if opts.jsonOutput {
					if werr := docscmd.WriteFailure(stdout, err); werr != nil {
						return werr
					}
				}
				return err
			}
			result, err := adr.LoadDir(dir)
			if err != nil {
				readErr := docscmd.Fail("invalid_input", "read ADR directory %s: %v", filepath.ToSlash(dir), err)
				if opts.jsonOutput {
					if werr := docscmd.WriteFailure(stdout, readErr); werr != nil {
						return werr
					}
				}
				return readErr
			}
			issues := make([]issueJSON, 0, len(result.Errors))
			for _, entry := range result.Errors {
				file := entry.File
				if displayDir != "" {
					file = displayFile(displayDir, entry.File)
				}
				issues = append(issues, issueJSON{File: file, Field: entry.Field, Message: entry.Message})
			}
			out := resultJSON{
				OK:      len(issues) == 0,
				Checked: result.Checked,
				Skipped: result.Skipped,
				Errors:  issues,
			}
			if opts.jsonOutput {
				if err := docscmd.Encode(stdout, out); err != nil {
					return err
				}
			} else {
				printHuman(stdout, out)
			}
			if len(issues) > 0 {
				return docscmd.Fail("adr_invalid", "ADR check failed with %d error(s)", len(issues))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&opts.adr, "adr", false, "run the ADR frontmatter check (required to opt in)")
	cmd.Flags().StringVar(&opts.adrDir, "adr-dir", "", "ADR directory to check (default: <project root>/docs/adr)")
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the check result as JSON")
	return cmd
}

func resolveDir(flag string) (dir, displayDir string, err error) {
	if flag != "" {
		return flag, filepath.ToSlash(filepath.Clean(flag)), nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", docscmd.Fail("invalid_input", "resolve working directory: %v", err)
	}
	root := findProjectRootUp(cwd)
	if root == "" {
		return "", "", docscmd.Fail("metadata_missing", "project metadata %s not found in %s or any parent directory; run inside a kratos-kit project or pass --adr-dir", meta.FileName, cwd)
	}
	return filepath.Join(root, "docs", "adr"), "docs/adr", nil
}

func findProjectRootUp(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for {
		info, err := os.Stat(filepath.Join(dir, meta.FileName))
		if err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func displayFile(dir, name string) string {
	if dir == "." {
		return filepath.ToSlash(name)
	}
	return filepath.ToSlash(filepath.Join(dir, name))
}

func printHuman(w io.Writer, out resultJSON) {
	if len(out.Errors) > 0 {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FILE\tFIELD\tMESSAGE")
		for _, issue := range out.Errors {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", issue.File, issue.Field, issue.Message)
		}
		_ = tw.Flush()
	}
	_, _ = fmt.Fprintf(w, "checked %d, skipped %d\n", out.Checked, out.Skipped)
}
