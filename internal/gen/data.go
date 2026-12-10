package gen

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// dataDownstreamEntry is one --downstream <app>.<RpcService> target: the
// downstream application and the RPC service kit generates adapters for.
type dataDownstreamEntry struct {
	// DownstreamApp is the application whose api package provides the service.
	DownstreamApp string
	// Service is the protobuf service name, e.g. StoreService.
	Service string
}

// dataOptions carries the flags of `gen data`.
type dataOptions struct {
	all         bool
	tables      []string
	downstreams []string
	dryRun      bool
	check       bool
}

func newDataCommand(runner tool.ToolRunner, catalog component.Catalog) *cobra.Command {
	var opts dataOptions
	cmd := &cobra.Command{
		Use:   "data <app> (--all | --table <t>... | --downstream <app>.<RpcService>...)",
		Short: "Generate the data layer for an application",
		Long: `Generate the data layer of an application: for every downstream RPC
service named with --downstream, the strongly typed Clients field, the
endpoint config, the data-layer adapter with typed client and Repo, and the
biz view + downstream Repo interface.

Requires the grpc-client component installed into the application
(run 'kratos-kit app component add <app> grpc-client' first). The endpoint
comes from the downstream's interface proto; config.yaml stays the root key
clients:.

--all discovers every downstream service of the project's other applications
and generates their adapters; --table (table CRUD from migrations) is not
supported yet and arrives with the data backend ticket. --downstream only
generates the adapters of the named services.`,
		Example: `  # Generate the adapters for the downstream services of an interface app
  kratos-kit gen data staff --downstream fulfillment.StoreService

  # Generate for several downstream services
  kratos-kit gen data staff --downstream fulfillment.StoreService --downstream queue.QueueService`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Runtime errors are single-line; only usage errors print usage.
			cmd.SilenceUsage = true
			cmd.Root().SilenceUsage = true
			return runGenData(cmd, args[0], opts, runner, catalog)
		},
	}
	cmd.Flags().BoolVar(&opts.all, "all", false, "generate for every downstream service of the project (table mode arrives with the data backend)")
	cmd.Flags().StringSliceVar(&opts.tables, "table", nil, "generate for the named tables")
	cmd.Flags().StringSliceVar(&opts.downstreams, "downstream", nil, "generate a downstream adapter for <app>.<RpcService>")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "print what would be generated without writing")
	cmd.Flags().BoolVar(&opts.check, "check", false, "verify the installed state without writing; exit non-zero on drift")
	return cmd
}

// runGenData runs one gen data command: downstream mode for interface apps,
// table mode for service apps with an installed data generator.
func runGenData(cmd *cobra.Command, appName string, opts dataOptions, runner tool.ToolRunner, catalog component.Catalog) error {
	if opts.dryRun && opts.check {
		return fmt.Errorf("--dry-run and --check are mutually exclusive")
	}
	if opts.all && (len(opts.tables) > 0 || len(opts.downstreams) > 0) {
		return fmt.Errorf("--all cannot be combined with --table or --downstream")
	}
	if !opts.all && len(opts.tables) == 0 && len(opts.downstreams) == 0 {
		return fmt.Errorf("gen data needs --all, --table or --downstream")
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
	if app.Layer != "interface" {
		return fmt.Errorf("gen data --downstream only generates downstream adapters in interface applications; app %q is a %s application", appName, app.Layer)
	}

	// Downstream mode requires the grpc-client component installed.
	installed := map[string]bool{}
	for _, component := range app.Components {
		installed[component.Name] = true
	}
	if !installed["grpc-client"] {
		return fmt.Errorf("app %q has no grpc-client component; run `kratos-kit app component add %s grpc-client` first", appName, appName)
	}

	if opts.tables != nil {
		return fmt.Errorf("--table is not supported yet; gen data --downstream generates the downstream adapters of interface applications")
	}
	if opts.all {
		// Full discovery: every registered service app in the project that
		// the named app does not already have adapters for.
		entries, err := discoverDownstreams(root, appName)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			fmt.Fprintf(cmd.OutOrStdout(), "gen data %s --all: no downstream services to generate\n", appName)
			return nil
		}
		opts.downstreams = nil
		for _, entry := range entries {
			opts.downstreams = append(opts.downstreams, entry.DownstreamApp+"."+entry.Service)
		}
	}

	return runGenDataDownstream(cmd, root, *app, opts, runner, catalog)
}

// discoverDownstreams finds every service-style RPC service in the project's
// interface apps other than the named app itself, as candidates for full
// generation. Service apps' internal protos are the downstream contract.
func discoverDownstreams(root, appName string) ([]dataDownstreamEntry, error) {
	entries := []dataDownstreamEntry{}
	apiRoot := filepath.Join(root, "api")
	dirs, err := os.ReadDir(apiRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return entries, nil
		}
		return nil, fmt.Errorf("read %s: %w", apiRoot, err)
	}
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		app := dir.Name()
		if app == appName {
			continue
		}
		v1 := filepath.Join(apiRoot, app, "v1")
		services, err := scanServices(v1)
		if err != nil {
			return nil, err
		}
		for _, service := range services {
			entries = append(entries, dataDownstreamEntry{DownstreamApp: app, Service: service})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].DownstreamApp != entries[j].DownstreamApp {
			return entries[i].DownstreamApp < entries[j].DownstreamApp
		}
		return entries[i].Service < entries[j].Service
	})
	return entries, nil
}

// runGenDataDownstream generates the adapters of the named downstream
// services: typed Clients config, endpoint, adapter, Repo, biz view, wire
// providers, then regenerates conf and wire through the tool runner.
func runGenDataDownstream(cmd *cobra.Command, root string, app meta.App, opts dataOptions, runner tool.ToolRunner, catalog component.Catalog) error {
	entries, err := resolveDownstreams(root, opts.downstreams)
	if err != nil {
		return err
	}

	module, err := gomod.Module(root)
	if err != nil {
		return err
	}
	apiPaths := make([]string, 0, len(entries))
	for _, entry := range entries {
		apiPaths = append(apiPaths, filepath.Join("api", entry.DownstreamApp, "v1"))
	}
	r := &genRun{
		root:     root,
		app:      app,
		runner:   runner,
		dryRun:   opts.dryRun,
		check:    opts.check,
		stdout:   cmd.OutOrStdout(),
		module:   module,
		apiPaths: apiPaths,
	}

	for _, entry := range entries {
		if err := r.addDownstream(entry); err != nil {
			return err
		}
	}
	if len(r.changes) == 0 && !opts.check {
		fmt.Fprintf(r.stdout, "gen data %s: nothing to generate (downstream services already have adapters)\n", app.Name)
		return nil
	}
	if opts.dryRun || opts.check {
		return r.report()
	}
	return r.apply()
}

// resolveDownstreams parses the --downstream list into entries, reporting
// malformed names and unknown services.
func resolveDownstreams(root string, names []string) ([]dataDownstreamEntry, error) {
	entries := make([]dataDownstreamEntry, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		appName, serviceName, ok := strings.Cut(name, ".")
		if !ok {
			return nil, fmt.Errorf("--downstream %q needs the form <app>.<RpcService>", name)
		}
		if !naming.ValidName(appName) {
			return nil, fmt.Errorf("--downstream app %q is not a valid name", appName)
		}
		services, err := scanServices(filepath.Join(root, "api", appName, "v1"))
		if err != nil {
			return nil, err
		}
		found := false
		for _, service := range services {
			if service == serviceName {
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("--downstream %q: service %q not found in %s; run `kratos-kit app list` to see registered apps, or check the service name in api/%s/v1", name, serviceName, appName, appName)
		}
		key := appName + "." + serviceName
		if seen[key] {
			continue
		}
		seen[key] = true
		entries = append(entries, dataDownstreamEntry{DownstreamApp: appName, Service: serviceName})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].DownstreamApp != entries[j].DownstreamApp {
			return entries[i].DownstreamApp < entries[j].DownstreamApp
		}
		return entries[i].Service < entries[j].Service
	})
	return entries, nil
}

// scanServices walks api/<app>/v1/*.proto and returns the service declarations.
func scanServices(dir string) ([]string, error) {
	var services []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".proto") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "service ") {
				rest := strings.TrimPrefix(trimmed, "service ")
				rest = strings.TrimSuffix(rest, "{")
				services = append(services, strings.TrimSpace(rest))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(services)
	return services, nil
}
