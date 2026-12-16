// Package new implements the kratos-kit project new command.
package new

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/mod/module"

	"github.com/dxinli/kratos-kit/internal/layout"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/naming"
)

type newOptions struct {
	layout    string
	module    string
	name      string
	envPrefix string
	ref       string
}

// NewCommand returns the kratos-kit project new command.
func NewCommand() *cobra.Command {
	var opts newOptions
	cmd := &cobra.Command{
		Use:   "new <dir>",
		Short: "Generate a minimal project skeleton from a layout",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runNew(args[0], opts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&opts.layout, "layout", "", "layout source: local path or git URL (default: built-in layout)")
	cmd.Flags().StringVar(&opts.module, "module", "", "Go module path for the new project (required)")
	cmd.Flags().StringVar(&opts.name, "name", "", "project name (default: target directory basename)")
	cmd.Flags().StringVar(&opts.envPrefix, "env-prefix", "", "environment variable prefix (default: name uppercased with '-' replaced by '_')")
	cmd.Flags().StringVar(&opts.ref, "ref", "", "git ref for a remote layout (not supported for local layouts)")
	return cmd
}

func runNew(dir string, opts newOptions, stdout, stderr io.Writer) error {
	if opts.module == "" {
		return fmt.Errorf("--module is required")
	}
	if opts.layout == "" && opts.ref != "" {
		return fmt.Errorf("--ref requires a git URL layout; the default layout is built-in")
	}
	if opts.layout != "" {
		if err := layout.RequireGit(); err != nil {
			return err
		}
	}
	if err := module.CheckPath(opts.module); err != nil {
		return fmt.Errorf("invalid --module %q: %v", opts.module, err)
	}

	target, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("invalid target directory %q: %v", dir, err)
	}
	name := opts.name
	if name == "" {
		name = filepath.Base(target)
	}
	if !naming.ValidName(name) {
		return fmt.Errorf("invalid --name %q: must match %s; pass --name explicitly if the target directory name is not a valid project name", name, naming.NamePattern)
	}
	envPrefix := opts.envPrefix
	if envPrefix == "" {
		envPrefix = naming.EnvPrefixFromName(name)
	}
	if !naming.ValidEnvPrefix(envPrefix) {
		return fmt.Errorf("invalid --env-prefix %q: must match %s and not end with '_'", envPrefix, naming.EnvPrefixPattern)
	}

	var source *layout.Source
	if opts.layout == "" {
		source, err = layout.ResolveBuiltin()
	} else {
		source, err = layout.Resolve(opts.layout, opts.ref)
	}
	if err != nil {
		return err
	}
	defer func() { _ = source.Cleanup() }()
	sourceIdentity, err := readSourceIdentity(source.Root())
	if err != nil {
		return err
	}
	if err := validateTarget(target, source.Root()); err != nil {
		return err
	}
	targetIdentity := projectIdentity{module: opts.module, name: name, envPrefix: envPrefix}
	rewriter := newIdentityRewriter(sourceIdentity, targetIdentity)

	entries, warnings, err := source.TrackedEntries(isExcluded)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		_, _ = fmt.Fprintf(stderr, "warning: %s\n", warning)
	}

	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("create target directory %s: %v", target, err)
	}
	rewritten, err := copyEntries(source.Root(), target, entries, rewriter)
	if err != nil {
		return err
	}
	requiredDirs := []string{"api", "app", "deploy/compose/services"}
	var emptyDirs []string
	for _, rel := range requiredDirs {
		abs := filepath.Join(target, filepath.FromSlash(rel))
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return fmt.Errorf("create directory %s: %v", rel, err)
		}
		entries, err := os.ReadDir(abs)
		if err != nil {
			return fmt.Errorf("read directory %s: %v", rel, err)
		}
		if len(entries) == 0 {
			emptyDirs = append(emptyDirs, rel)
		}
	}

	// Metadata is written last, after the skeleton is in place: kit is the
	// sole writer of kratos-kit.toml, and a failed run leaves no registry.
	project, err := newProjectRecord(target, source, targetIdentity.name)
	if err != nil {
		return err
	}
	if err := meta.WriteFile(meta.ProjectRoot(target), meta.Record{
		Schema:  meta.Schema,
		Project: project,
	}); err != nil {
		return fmt.Errorf("write project metadata: %v", err)
	}

	printSummary(stdout, newSummary{
		layout:    source,
		target:    target,
		identity:  targetIdentity,
		copied:    len(entries),
		rewritten: rewritten,
		emptyDirs: emptyDirs,
	})
	return nil
}

// newProjectRecord builds the metadata project entry for a freshly generated
// project: name from the target identity, layout fields shared with project
// init (local layouts stored relative to the project root, git URLs with
// their resolved ref and commit).
func newProjectRecord(target string, source *layout.Source, name string) (meta.Project, error) {
	project, err := layout.Record(target, source)
	if err != nil {
		return meta.Project{}, err
	}
	project.Name = name
	return project, nil
}

// newSummary is the successful outcome of a project new run, rendered to
// stdout.
type newSummary struct {
	layout    *layout.Source
	target    string
	identity  projectIdentity
	copied    int
	rewritten int
	emptyDirs []string
}

func printSummary(w io.Writer, summary newSummary) {
	_, _ = fmt.Fprintf(w, "Layout: %s\n", summary.layout.Describe())
	_, _ = fmt.Fprintf(w, "Target: %s\n", summary.target)
	_, _ = fmt.Fprintf(w, "Name: %s\n", summary.identity.name)
	_, _ = fmt.Fprintf(w, "Env prefix: %s\n", summary.identity.envPrefix)
	_, _ = fmt.Fprintf(w, "Copied: %d files\n", summary.copied)
	_, _ = fmt.Fprintf(w, "Rewritten: %d files\n", summary.rewritten)
	_, _ = fmt.Fprintf(w, "Empty directories: %s\n", strings.Join(summary.emptyDirs, ", "))
	_, _ = fmt.Fprintf(w, "Next steps:\n")
	_, _ = fmt.Fprintf(w, "  cd %s\n", summary.target)
	_, _ = fmt.Fprintf(w, "  make setup\n")
	_, _ = fmt.Fprintf(w, "  make gen\n")
}
