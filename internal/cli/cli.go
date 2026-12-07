package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/mod/module"
)

var (
	projectNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	envPrefixRE   = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
)

type newOptions struct {
	layout    string
	module    string
	name      string
	envPrefix string
	ref       string
}

// Execute runs the CLI with the given arguments. It is the single seam used by
// tests: behavior is observed through the arguments, stdout, stderr and exit
// code, never through internal functions.
func Execute(args []string, stdout, stderr io.Writer) int {
	root := newRootCmd(stdout, stderr)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.Execute(); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

func newRootCmd(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "kratos-kit",
		Short:         "Generate Kratos project and application skeletons",
		SilenceErrors: true,
	}
	root.AddCommand(newNewCmd(stdout, stderr))
	return root
}

func newNewCmd(stdout, stderr io.Writer) *cobra.Command {
	var opts newOptions
	cmd := &cobra.Command{
		Use:   "new <dir>",
		Short: "Generate a minimal project skeleton from a layout",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runNew(args[0], opts, stdout, stderr)
		},
	}
	cmd.Flags().StringVar(&opts.layout, "layout", "", "local path to the layout git work tree (required)")
	cmd.Flags().StringVar(&opts.module, "module", "", "Go module path for the new project (required)")
	cmd.Flags().StringVar(&opts.name, "name", "", "project name (default: target directory basename)")
	cmd.Flags().StringVar(&opts.envPrefix, "env-prefix", "", "environment variable prefix (default: name uppercased with '-' replaced by '_')")
	cmd.Flags().StringVar(&opts.ref, "ref", "", "git ref for a remote layout (not supported for local layouts)")
	return cmd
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
	if !projectNameRE.MatchString(name) {
		return fmt.Errorf("invalid --name %q: must match %s; pass --name explicitly if the target directory name is not a valid project name", name, projectNameRE)
	}
	envPrefix := opts.envPrefix
	if envPrefix == "" {
		envPrefix = envPrefixFromName(name)
	}
	if !envPrefixRE.MatchString(envPrefix) || strings.HasSuffix(envPrefix, "_") {
		return fmt.Errorf("invalid --env-prefix %q: must match %s and not end with '_'", envPrefix, envPrefixRE)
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
	if at := strings.LastIndex(layout, "@"); at >= 0 {
		user := layout[:at]
		if user == "" || strings.ContainsAny(user, `/\`) {
			return false
		}
		userHost = layout[at+1:]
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
