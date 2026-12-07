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
	if looksLikeGitURL(opts.layout) {
		return fmt.Errorf("git URL layouts are not supported yet: %s", opts.layout)
	}
	if opts.ref != "" {
		return fmt.Errorf("--ref requires a git URL layout; %s is a local path", opts.layout)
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
		envPrefix = strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
	}
	if !envPrefixRE.MatchString(envPrefix) || strings.HasSuffix(envPrefix, "_") {
		return fmt.Errorf("invalid --env-prefix %q: must match %s and not end with '_'", envPrefix, envPrefixRE)
	}

	layout, err := loadLocalLayout(opts.layout)
	if err != nil {
		return err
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

	entries, warnings, err := layout.files()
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

	printSummary(stdout, layout.root, target, targetIdentity, len(entries), rewritten, emptyDirs)
	return nil
}

func looksLikeGitURL(layout string) bool {
	return strings.Contains(layout, "://") || strings.HasPrefix(layout, "git@")
}

func printSummary(w io.Writer, layoutRoot, target string, identity projectIdentity, copied, rewritten int, emptyDirs []string) {
	fmt.Fprintf(w, "Layout: local (%s)\n", layoutRoot)
	fmt.Fprintf(w, "Target: %s\n", target)
	fmt.Fprintf(w, "Name: %s\n", identity.name)
	fmt.Fprintf(w, "Env prefix: %s\n", identity.envPrefix)
	fmt.Fprintf(w, "Copied: %d files\n", copied)
	fmt.Fprintf(w, "Rewritten: %d files\n", rewritten)
	fmt.Fprintf(w, "Empty directories: %s\n", strings.Join(emptyDirs, ", "))
	fmt.Fprintf(w, "Next steps:\n")
	fmt.Fprintf(w, "  cd %s\n", target)
	fmt.Fprintf(w, "  make setup\n")
	fmt.Fprintf(w, "  make gen\n")
}
