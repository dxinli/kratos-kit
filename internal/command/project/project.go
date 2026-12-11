// Package project implements the kratos-kit new command.
package project

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/mod/module"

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

// NewCommand returns the kratos-kit new command, root-level so
// `kratos-kit new <dir>` keeps working alongside `kratos-kit project init`.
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
	cmd.Flags().StringVar(&opts.layout, "layout", "", "local path to the layout git work tree (required)")
	cmd.Flags().StringVar(&opts.module, "module", "", "Go module path for the new project (required)")
	cmd.Flags().StringVar(&opts.name, "name", "", "project name (default: target directory basename)")
	cmd.Flags().StringVar(&opts.envPrefix, "env-prefix", "", "environment variable prefix (default: name uppercased with '-' replaced by '_')")
	cmd.Flags().StringVar(&opts.ref, "ref", "", "git ref for a remote layout (not supported for local layouts)")
	return cmd
}

// NewProjectCommand returns the kratos-kit project command group, which
// registers an existing project in the metadata registry.
func NewProjectCommand() *cobra.Command {
	group := &cobra.Command{
		Use:   "project",
		Short: "Project-level registry commands",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	group.AddCommand(newInitCommand())
	return group
}

func runNew(dir string, opts newOptions, stdout, stderr io.Writer) error {
	if opts.layout == "" {
		return fmt.Errorf("--layout is required")
	}
	if opts.module == "" {
		return fmt.Errorf("--module is required")
	}
	if err := requireGit(); err != nil {
		return err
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

	layout, err := resolveLayout(opts.layout, opts.ref)
	if err != nil {
		return err
	}
	if layout.cleanup != nil {
		defer func() { _ = layout.cleanup() }()
	}
	sourceIdentity, err := readSourceIdentity(layout.root)
	if err != nil {
		return err
	}
	if err := validateTarget(target, layout.root); err != nil {
		return err
	}
	targetIdentity := projectIdentity{module: opts.module, name: name, envPrefix: envPrefix}
	rewriter := newIdentityRewriter(sourceIdentity, targetIdentity)

	entries, warnings, err := layout.trackedEntries()
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		fmt.Fprintf(stderr, "warning: %s\n", warning)
	}

	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("create target directory %s: %v", target, err)
	}
	rewritten, err := copyEntries(layout.root, target, entries, rewriter)
	if err != nil {
		return err
	}
	emptyDirs := []string{"api", "app", "deploy/compose/services"}
	for _, rel := range emptyDirs {
		if err := os.MkdirAll(filepath.Join(target, filepath.FromSlash(rel)), 0o755); err != nil {
			return fmt.Errorf("create empty directory %s: %v", rel, err)
		}
	}

	// Metadata is written last, after the skeleton is in place: kit is the
	// sole writer of kratos-kit.toml, and a failed run leaves no registry.
	project, err := newProjectRecord(target, layout, targetIdentity.name)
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
		layout:    layout,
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
func newProjectRecord(target string, layout *layout, name string) (meta.Project, error) {
	project, err := layoutRecord(target, layout)
	if err != nil {
		return meta.Project{}, err
	}
	project.Name = name
	return project, nil
}

// newSummary is the successful outcome of a `new` run, rendered to stdout.
type newSummary struct {
	layout    *layout
	target    string
	identity  projectIdentity
	copied    int
	rewritten int
	emptyDirs []string
}

// looksLikeGitURL reports whether a --layout value denotes a remote repository
// rather than a local path. It recognises URL schemes, the conventional git@
// scp form, and scp-style [user@]host:path references.
func looksLikeGitURL(layout string) bool {
	if strings.Contains(layout, "://") || strings.HasPrefix(layout, "git@") {
		return true
	}
	return looksLikeSCPLayout(layout)
}

// looksLikeSCPLayout recognises scp-style git references such as
// user@host:org/repo or host:org/repo. Absolute and ./-relative paths are
// rejected outright, Windows drive paths are rejected as single-letter hosts,
// and a bare colon-containing path is only treated as remote when it is
// unambiguous: a dotted or localhost host, an explicit user, or a path with a
// separator.
func looksLikeSCPLayout(layout string) bool {
	if filepath.IsAbs(layout) || strings.HasPrefix(layout, "./") || strings.HasPrefix(layout, "../") {
		return false
	}
	userHost := layout
	hasUser := false
	if user, host, ok := strings.CutLast(layout, "@"); ok {
		if user == "" || strings.ContainsAny(user, `/\`) {
			return false
		}
		userHost = host
		hasUser = true
	}
	colon := strings.Index(userHost, ":")
	if colon <= 0 || colon == len(userHost)-1 {
		return false
	}
	host, path := userHost[:colon], userHost[colon+1:]
	if !validSCPHost(host) || path == "" || strings.ContainsAny(host, `/\`) {
		return false
	}
	// A single-letter host is a Windows drive specifier, not a remote host.
	if len(host) == 1 && isASCIIAlpha(host[0]) {
		return false
	}
	return strings.Contains(host, ".") || host == "localhost" || hasUser || strings.Contains(path, "/")
}

func validSCPHost(host string) bool {
	if host == "" {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func printSummary(w io.Writer, summary newSummary) {
	fmt.Fprintf(w, "Layout: %s\n", summary.layout.describe())
	fmt.Fprintf(w, "Target: %s\n", summary.target)
	fmt.Fprintf(w, "Name: %s\n", summary.identity.name)
	fmt.Fprintf(w, "Env prefix: %s\n", summary.identity.envPrefix)
	fmt.Fprintf(w, "Copied: %d files\n", summary.copied)
	fmt.Fprintf(w, "Rewritten: %d files\n", summary.rewritten)
	fmt.Fprintf(w, "Empty directories: %s\n", strings.Join(summary.emptyDirs, ", "))
	fmt.Fprintf(w, "Next steps:\n")
	fmt.Fprintf(w, "  cd %s\n", summary.target)
	fmt.Fprintf(w, "  make setup\n")
	fmt.Fprintf(w, "  make gen\n")
}
