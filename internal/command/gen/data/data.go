package data

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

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
// runGenDataDownstream generates the adapters of the named downstream
// services: typed Clients config, endpoint, adapter, Repo, biz view, wire
// providers, then regenerates conf and wire through the tool runner.
func runGenDataDownstream(cmd *cobra.Command, root string, app meta.App, opts dataOptions, runner tool.ToolRunner) error {
	entries, err := resolveDownstreams(root, opts.downstreams)
	if err != nil {
		return err
	}

	apiPaths := make([]string, 0, len(entries))
	for _, entry := range entries {
		apiPaths = append(apiPaths, filepath.Join("api", entry.DownstreamApp, "v1"))
	}
	module, _ := gomod.Module(root)
	r := &genRun{
		opts: Options{
			ProjectRoot: root,
			App:         app,
			Runner:      runner,
			DryRun:      opts.dryRun,
			Check:       opts.check,
			Stdout:      cmd.OutOrStdout(),
		},
		appDir:  filepath.ToSlash(filepath.Join("app", app.Layer, app.Name)),
		apiPath: apiPaths[0],
		module:  module,
	}

	targets := planAdapterTargets(root, r.appDir, entries)
	r.appTargets = map[string]string{}
	for _, entry := range entries {
		r.appTargets[entry.DownstreamApp] = targets[downstreamKey(entry)]
	}
	for _, entry := range entries {
		if err := r.addDownstream(entry, targets[downstreamKey(entry)]); err != nil {
			return err
		}
	}
	if len(r.changes) == 0 && !opts.check {
		_, _ = fmt.Fprintf(r.opts.Stdout, "gen data %s: nothing to generate (downstream services already have adapters)\n", app.Name)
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
	servicesByApp := map[string][]string{}
	for _, name := range names {
		appName, serviceName, ok := strings.Cut(name, ".")
		if !ok {
			return nil, fmt.Errorf("--downstream %q needs the form <app>.<RpcService>", name)
		}
		if !naming.ValidName(appName) {
			return nil, fmt.Errorf("--downstream app %q is not a valid name", appName)
		}
		services, cached := servicesByApp[appName]
		if !cached {
			scanned, err := scanServices(filepath.Join(root, "api", appName, "v1"))
			if err != nil {
				return nil, err
			}
			services = scanned
			servicesByApp[appName] = services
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
	slices.SortFunc(entries, func(a, b dataDownstreamEntry) int {
		if c := strings.Compare(a.DownstreamApp, b.DownstreamApp); c != 0 {
			return c
		}
		return strings.Compare(a.Service, b.Service)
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
		for line := range strings.SplitSeq(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if rest, ok := strings.CutPrefix(trimmed, "service "); ok {
				rest = strings.TrimSuffix(rest, "{")
				services = append(services, strings.TrimSpace(rest))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(services)
	return services, nil
}
