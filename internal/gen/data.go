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
		apiPath: apiPaths[0],
		module:  module,
	}

	for _, entry := range entries {
		if err := r.addDownstream(entry); err != nil {
			return err
		}
	}
	if len(r.changes) == 0 && !opts.check {
		fmt.Fprintf(r.opts.Stdout, "gen data %s: nothing to generate (downstream services already have adapters)\n", app.Name)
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
