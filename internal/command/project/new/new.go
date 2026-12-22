// Package new implements the kratos-kit project new command.
package new

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"golang.org/x/mod/module"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/gitsource"
	"github.com/dxinli/kratos-kit/internal/layout"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/tool"
)

type newOptions struct {
	layout    string
	module    string
	name      string
	envPrefix string
	ref       string

	preset     string
	presetRef  string
	blueprint  string
	adrDir     string
	dryRun     bool
	resume     bool
	jsonOutput bool
}

// NewCommand returns the kratos-kit project new command with injected tool and
// component-catalog dependencies. Preset/blueprint orchestration uses them to
// reuse app new and component add; the legacy skeleton flow ignores them.
func NewCommand(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	var opts newOptions
	cmd := &cobra.Command{
		Use:   "new <dir>",
		Short: "Generate a project skeleton, optionally orchestrated from a preset and blueprint",
		Long: `Generate a project from a layout, optionally orchestrating presets and
blueprints into deterministic existing steps: project skeleton, application
skeletons (app new), component installation (app component add) and initial
managed documentation rendering.

Without --preset/--blueprint the command keeps the original skeleton flow.
With --preset and/or --blueprint (or a pre-seeded target blueprint.toml) it
preflights everything before writing: preset/blueprint validation, ADR lookup,
target state, component DAG closures and tool preflight. Steps run in a fixed
order (skeleton, apps by layer then name, components in DAG order, docs), each
atomic with its own snapshot/rollback and metadata written last on success.
A failed step leaves the completed prefix intact and prints an executable
--resume command.

--dry-run validates and prints the complete plan without writing anything.
--resume continues a partially completed project with matching inputs and
metadata, skipping satisfied steps. --json prints the stable result/plan object
or a unified {"ok":false,"error":{...}} failure object and exits non-zero.`,
		Example: `  kratos-kit project new demo --module example.com/demo
  kratos-kit project new demo --module example.com/demo --preset default --blueprint blueprint.toml --dry-run --json
  kratos-kit project new demo --module example.com/demo --preset default --blueprint blueprint.toml --resume`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runNewCommand(args[0], opts, runner, catalog, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&opts.layout, "layout", "", "layout source: local path or git URL (default: built-in layout)")
	cmd.Flags().StringVar(&opts.module, "module", "", "Go module path for the new project (required)")
	cmd.Flags().StringVar(&opts.name, "name", "", "project name (default: target directory basename)")
	cmd.Flags().StringVar(&opts.envPrefix, "env-prefix", "", "environment variable prefix (default: name uppercased with '-' replaced by '_')")
	cmd.Flags().StringVar(&opts.ref, "ref", "", "git ref for a remote layout (not supported for local layouts)")
	cmd.Flags().StringVar(&opts.preset, "preset", "", "preset reference: builtin name, local directory or git URL")
	cmd.Flags().StringVar(&opts.presetRef, "preset-ref", "", "git ref for a git URL preset")
	cmd.Flags().StringVar(&opts.blueprint, "blueprint", "", "consumer-owned blueprint file (read-only; default: <dir>/blueprint.toml when present)")
	cmd.Flags().StringVar(&opts.adrDir, "adr-dir", "", "directory for blueprint ADR reference validation (default: <dir>/docs/adr)")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "validate and print the plan without writing anything")
	cmd.Flags().BoolVar(&opts.resume, "resume", false, "continue a partially completed project with the same inputs")
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "print the result or plan as JSON")
	return cmd
}

func runNewCommand(dir string, opts newOptions, runner tool.ToolRunner, catalog component.Catalog, stdout, stderr io.Writer) error {
	err := runNewInternal(dir, opts, runner, catalog, stdout, stderr)
	if err != nil && opts.jsonOutput {
		if werr := writeFailureJSON(stdout, err); werr != nil {
			return werr
		}
	}
	return err
}

// runContext is the validated common input shared by the legacy skeleton flow
// and preset/blueprint orchestration.
type runContext struct {
	dirArg         string
	target         string
	name           string
	envPrefix      string
	source         *layout.Source
	sourceIdentity projectIdentity
	targetIdentity projectIdentity
	rewriter       *identityRewriter
}

func runNewInternal(dir string, opts newOptions, runner tool.ToolRunner, catalog component.Catalog, stdout, stderr io.Writer) error {
	ctx, err := prepareRun(dir, opts)
	if err != nil {
		return err
	}
	defer func() { _ = ctx.source.Cleanup() }()

	bp := detectBlueprint(ctx.target, opts)
	orchestrate := opts.preset != "" || opts.presetRef != "" || bp.present || opts.adrDir != "" ||
		opts.dryRun || opts.resume || opts.jsonOutput
	if !orchestrate {
		return runLegacy(ctx, catalog, stdout, stderr)
	}
	return runOrchestrated(ctx, opts, runner, catalog, stdout, stderr, bp)
}

// prepareRun validates the common flags and resolves the layout source before
// any target directory is touched.
func prepareRun(dir string, opts newOptions) (*runContext, error) {
	if opts.module == "" {
		return nil, fmt.Errorf("--module is required")
	}
	if opts.layout == "" && opts.ref != "" {
		return nil, fmt.Errorf("--ref requires a git URL layout; the default layout is built-in")
	}
	if opts.layout != "" {
		if err := gitsource.RequireGit(); err != nil {
			return nil, err
		}
	}
	if err := module.CheckPath(opts.module); err != nil {
		return nil, fmt.Errorf("invalid --module %q: %v", opts.module, err)
	}

	target, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("invalid target directory %q: %v", dir, err)
	}
	name := opts.name
	if name == "" {
		name = filepath.Base(target)
	}
	if !naming.ValidName(name) {
		return nil, fmt.Errorf("invalid --name %q: must match %s; pass --name explicitly if the target directory name is not a valid project name", name, naming.NamePattern)
	}
	envPrefix := opts.envPrefix
	if envPrefix == "" {
		envPrefix = naming.EnvPrefixFromName(name)
	}
	if !naming.ValidEnvPrefix(envPrefix) {
		return nil, fmt.Errorf("invalid --env-prefix %q: must match %s and not end with '_'", envPrefix, naming.EnvPrefixPattern)
	}

	var source *layout.Source
	if opts.layout == "" {
		source, err = layout.ResolveBuiltin()
	} else {
		source, err = layout.Resolve(opts.layout, opts.ref)
	}
	if err != nil {
		return nil, err
	}
	sourceIdentity, err := readSourceIdentity(source.Root())
	if err != nil {
		_ = source.Cleanup()
		return nil, err
	}
	targetIdentity := projectIdentity{module: opts.module, name: name, envPrefix: envPrefix}
	return &runContext{
		dirArg:         dir,
		target:         target,
		name:           name,
		envPrefix:      envPrefix,
		source:         source,
		sourceIdentity: sourceIdentity,
		targetIdentity: targetIdentity,
		rewriter:       newIdentityRewriter(sourceIdentity, targetIdentity),
	}, nil
}

// detectBlueprint resolves the blueprint input: an explicit --blueprint path
// wins, otherwise <target>/blueprint.toml is used when present.
func detectBlueprint(target string, opts newOptions) blueprintInput {
	if opts.blueprint != "" {
		return blueprintInput{present: true, path: opts.blueprint, display: opts.blueprint}
	}
	autoPath := filepath.Join(target, "blueprint.toml")
	if info, err := os.Stat(autoPath); err == nil && !info.IsDir() {
		return blueprintInput{present: true, path: autoPath, display: "blueprint.toml"}
	}
	return blueprintInput{}
}
