// Package gen implements the kratos-kit gen command group: the data and API
// layer generators that run after app new and the component installs.
package gen

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// NewCommand returns the kratos-kit gen command group wired to the production
// tool runner and component catalog.
func NewCommand() *cobra.Command {
	return NewCommandWith(tool.NewRunner(), &component.EmbeddedCatalog{})
}

// NewCommandWith returns the gen command group with injected dependencies,
// the seam the root command and tests use to observe tool calls and catalog
// lookups.
func NewCommandWith(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gen",
		Short: "Generate data and API layer code",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newDataCommand(runner, catalog))
	cmd.AddCommand(newAPICommand(runner))
	return cmd
}

// dataOptions carries the flags of `gen data`.
type dataOptions struct {
	all         bool
	tables      []string
	downstreams []string
	dryRun      bool
	check       bool
}

// newDataCommand returns the kratos-kit gen data command: table mode for
// service apps (migrations-driven CRUD) and downstream mode for interface apps
// (gRPC client adapters).
func newDataCommand(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	var opts dataOptions
	cmd := &cobra.Command{
		Use:   "data <app> (--all | --table <t>... | --downstream <app>.<RpcService>...)",
		Short: "Generate the data layer for an application",
		Long: `Generate the data layer of an application: for every table named with
--all or --table, the sqlc queries, the sqlcgen-backed Repo implementation,
the biz domain struct and Repo interface, and the wire providers entry, then
a wire re-run; for every downstream named with --downstream, the strongly
typed Clients field, the endpoint config, the data-layer adapter with typed
client and Repo, and the biz view + downstream Repo interface.

Service applications take table mode from their SQL migrations; interface
applications take --downstream adapters for their gRPC clients.

Requires the sqlc data backend and its postgres dependency (table mode), or
the grpc-client component (downstream mode) installed into the application
(run "kratos-kit app component add <app> postgres sqlc" or "kratos-kit app
component add <app> grpc-client" first). Table mode never touches
conf.proto / config.yaml beyond the downstream config fields. Use --check
to verify an installed data layer without writing, --dry-run to print the
plan.`,
		Example: `  # Generate the data layer of every table in migrations
  kratos-kit gen data fulfillment --all

  # Generate for specific tables
  kratos-kit gen data fulfillment --table stores --table orders

  # Generate the downstream adapters of an interface app
  kratos-kit gen data staff --downstream fulfillment.StoreService`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runGenData(cmd, args[0], opts, runner, catalog)
		},
	}
	cmd.Flags().BoolVar(&opts.all, "all", false, "generate the data layer of every table in migrations")
	cmd.Flags().StringSliceVar(&opts.tables, "table", nil, "generate the data layer of the named tables")
	cmd.Flags().StringSliceVar(&opts.downstreams, "downstream", nil, "generate a downstream adapter for <app>.<RpcService>")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "print what would be generated without writing")
	cmd.Flags().BoolVar(&opts.check, "check", false, "verify the installed data layer without writing; exit non-zero on drift")
	return cmd
}

// runGenData locates the application in the registry and dispatches on its
// layer: table mode for service apps, downstream mode for interface apps.
func runGenData(cmd *cobra.Command, appName string, opts dataOptions, runner tool.ToolRunner, catalog component.Catalog) error {
	if opts.dryRun && opts.check {
		return fmt.Errorf("--dry-run and --check are mutually exclusive")
	}
	// Exactly one generation mode: --all (every table), --table <t>... or
	// --downstream <app>.<RpcService>... They never combine.
	modes := 0
	for _, set := range []bool{opts.all, len(opts.tables) > 0, len(opts.downstreams) > 0} {
		if set {
			modes++
		}
	}
	if modes != 1 {
		return fmt.Errorf("gen data needs exactly one of --all, --table <t>... or --downstream <app>.<RpcService>...")
	}
	root, err := gomod.FindProjectRoot(".")
	if err != nil {
		return err
	}
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		// meta.Load already hints at project init for a missing registry.
		return err
	}
	app := rec.AppByName(appName)
	if app == nil {
		return fmt.Errorf("app %q is not registered in %s; run `kratos-kit app list` to see registered apps", appName, meta.FileName)
	}
	if len(opts.downstreams) > 0 {
		if app.Layer != "interface" {
			return fmt.Errorf("gen data --downstream only generates downstream adapters in interface applications; app %q is a %s application", appName, app.Layer)
		}
		if !hasComponent(app, "grpc-client") {
			return fmt.Errorf("app %q has no grpc-client component; run `kratos-kit app component add %s grpc-client` first", appName, appName)
		}
		return runGenDataDownstream(cmd, root, *app, opts, runner, catalog)
	}
	if app.Layer != "service" {
		return fmt.Errorf("gen data table mode generates migrations-driven CRUD in service applications; app %q is a %s application", appName, app.Layer)
	}
	return Run(Options{
		ProjectRoot: root,
		App:         *app,
		All:         opts.all,
		Tables:      opts.tables,
		Catalog:     catalog,
		Runner:      runner,
		Stdout:      cmd.OutOrStdout(),
		Stderr:      cmd.ErrOrStderr(),
		DryRun:      opts.dryRun,
		Check:       opts.check,
	})
}

// hasComponent reports whether the app record carries the named component.
func hasComponent(app *meta.App, name string) bool {
	for _, c := range app.Components {
		if c.Name == name {
			return true
		}
	}
	return false
}
