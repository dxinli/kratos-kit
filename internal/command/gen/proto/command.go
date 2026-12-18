// Package proto implements `gen proto`: the standard CRUD proto contract of
// the Repos in biz/repo.go. It writes source protos only and runs no tools;
// compiling them through buf and generating the service → usecase → Repo
// chain belongs to gen api.
package proto

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// options carries the flags of `gen proto`.
type options struct {
	all    bool
	repos  []string
	dryRun bool
	check  bool
}

// NewCommand returns the gen proto command. It takes no tool runner: the
// command only writes source protos, and gen api's buf step compiles them.
func NewCommand() *cobra.Command {
	var opts options
	cmd := &cobra.Command{
		Use:   "proto <app> (--all | --repo <Name>...)",
		Short: "Generate the standard CRUD proto contract of an application",
		Long: `Generate the standard CRUD proto (Create / Get / List / Update /
Delete, each annotated "// repo: <Repo>.<Method>") of every Repo in
biz/repo.go that has no corresponding proto service.

gen proto writes source protos only; it runs no tools. Run
"kratos-kit gen api <app> --all" afterwards to compile the protos through buf
and generate the service → usecase → Repo chain. Interface applications
hand-write their protos; CRUD proto generation applies to service and admin
applications.

Use --repo <Name>... to target specific Repo interfaces (for example
StoreRepo) instead of --all. Existing protos are never rewritten: a Repo
already represented by a proto service is skipped.`,
		Example: `  # Generate the CRUD protos of every Repo lacking one
  kratos-kit gen proto fulfillment --all

  # Generate the CRUD proto of one Repo
  kratos-kit gen proto fulfillment --repo StoreRepo`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return run(cmd, args[0], opts)
		},
	}
	cmd.Flags().BoolVar(&opts.all, "all", false, "generate the CRUD proto of every Repo lacking one")
	cmd.Flags().StringSliceVar(&opts.repos, "repo", nil, "generate the CRUD proto of the named Repo interfaces only")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "print what would be generated without writing")
	cmd.Flags().BoolVar(&opts.check, "check", false, "verify that every Repo has a proto; exit non-zero on drift")
	return cmd
}

// run locates the application and runs one gen proto pass.
func run(cmd *cobra.Command, appName string, opts options) error {
	if opts.dryRun && opts.check {
		return fmt.Errorf("--dry-run and --check are mutually exclusive")
	}
	if opts.all && len(opts.repos) > 0 {
		return fmt.Errorf("--all cannot be combined with --repo")
	}
	if !opts.all && len(opts.repos) == 0 {
		return fmt.Errorf("gen proto needs --all or --repo <Name>")
	}
	root, app, err := meta.LoadApp(appName)
	if err != nil {
		return err
	}
	module, err := gomod.Module(root)
	if err != nil {
		return fmt.Errorf("read module: %w", err)
	}
	return Run(Options{
		ProjectRoot: root,
		App:         *app,
		Module:      module,
		All:         opts.all,
		Repos:       opts.repos,
		DryRun:      opts.dryRun,
		Check:       opts.check,
		Stdout:      cmd.OutOrStdout(),
		Stderr:      cmd.ErrOrStderr(),
	})
}
