package gen

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dxinli/kratos-kit/internal/gomod"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// apply snapshots every planned file, writes it, then regenerates the compile
// artifacts through the tool runner in the documented order: preflight, conf,
// wire, tidy, build. Any failure rolls the whole run back.
func (r *genRun) apply() error {
	module, err := gomod.Module(r.root)
	if err != nil {
		return err
	}
	r.module = module

	snapshot := map[string]string{}
	for _, change := range r.changes {
		path := filepath.Join(r.root, filepath.FromSlash(change.Path))
		if _, err := os.Stat(path); err == nil {
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read %s: %w", change.Path, err)
			}
			snapshot[change.Path] = string(data)
		}
	}

	fail := func(err error) error {
		for path, content := range snapshot {
			_ = os.WriteFile(filepath.Join(r.root, filepath.FromSlash(path)), []byte(content), 0o644)
		}
		return err
	}

	for _, change := range r.changes {
		if change.Content == "" {
			continue
		}
		path := filepath.Join(r.root, filepath.FromSlash(change.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fail(fmt.Errorf("create directory for %s: %w", change.Path, err))
		}
		if err := os.WriteFile(path, []byte(change.Content), 0o644); err != nil {
			return fail(fmt.Errorf("write %s: %w", change.Path, err))
		}
	}

	appDir := filepath.Join("app", r.app.Layer, r.app.Name)
	// The downstream API package's Go files must exist before tidy resolves
	// the adapter's imports; buf.gen.yaml carries the gRPC and HTTP plugins.
	downstreamAPI := ""
	if len(r.apiPaths) > 0 {
		downstreamAPI = r.apiPaths[0]
	}
	req := tool.Request{
		ProjectRoot: r.root,
		AppDir:      appDir,
		ConfPath:    filepath.Join(appDir, "internal", "conf"),
		APIPath:     downstreamAPI,
	}
	if err := r.runner.Preflight(req); err != nil {
		return fail(err)
	}
	if needsConfRegeneration(r.changes) {
		if err := r.runner.GenerateConf(req); err != nil {
			return fail(err)
		}
	}
	if downstreamAPI != "" {
		if err := r.runner.GenerateAPI(req); err != nil {
			return fail(err)
		}
	}
	if err := r.runner.GenerateWire(req); err != nil {
		return fail(err)
	}
	if err := r.runner.Tidy(req); err != nil {
		return fail(err)
	}
	if err := r.runner.Build(req); err != nil {
		return fail(err)
	}
	return nil
}

// needsConfRegeneration reports whether the plan touched a proto file, so
// the conf artifacts must be regenerated before wire.
func needsConfRegeneration(changes []genChange) bool {
	for _, change := range changes {
		if strings.HasSuffix(change.Path, ".proto") && change.Content != "" {
			return true
		}
	}
	return false
}

// report handles the read-only modes: --dry-run prints the plan and --check
// verifies the installed state without writing.
func (r *genRun) report() error {
	out := r.stdout
	if out == nil {
		out = &strings.Builder{}
	}
	if r.dryRun {
		fmt.Fprintf(out, "dry run for app %s (%s):\n", r.app.Name, r.app.Layer)
		for _, change := range r.changes {
			status := "write"
			if !change.Create {
				status = "exists"
			}
			fmt.Fprintf(out, "  %s %s (%s)\n", status, change.Path, change.Kind)
		}
		return nil
	}
	fmt.Fprintf(out, "check passed for app %s (%s)\n", r.app.Name, r.app.Layer)
	return nil
}
