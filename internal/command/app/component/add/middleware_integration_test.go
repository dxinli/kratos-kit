package add_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/component"
)

// TestComponentAddMiddlewareService installs the three middleware components
// into a service app with the embedded catalog and a no-op runner: the fixed
// slot order, the constructor parameters, the provider set, the shared config
// and the metadata must all line up.
func TestComponentAddMiddlewareService(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	apptest.WriteFile(t, root, "buf.yaml", "version: v2\nmodules:\n  - path: app\n")
	runner := &apptest.FakeToolRunner{T: t, WriteArtifacts: true}
	catalog := &component.EmbeddedCatalog{}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d; stderr:\n%s", code, stderr)
	}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "component", "add", "demo", "logging", "tracing", "auth"); code != 0 {
		t.Fatalf("component add exit code = %d; stderr:\n%s", code, stderr)
	}

	dir := filepath.Join(root, "app", "service", "demo")
	grpc := readFile(t, filepath.Join(dir, "internal", "server", "grpc.go"))
	assertInOrder(t, grpc,
		"recovery.Recovery()",
		"// kratos-kit:middleware-tracing",
		"tracingMiddleware(tp)",
		"// kratos-kit:middleware-logging",
		"loggingMiddleware(logger)",
		"// kratos-kit:middleware-auth",
		"authMiddleware(authCfg)",
		"validation.Middleware()",
	)
	for _, want := range []string{
		"// kratos-kit:server-params",
		"authCfg *conf.Auth,",
		"tp trace.TracerProvider,",
		"logger *slog.Logger,",
	} {
		if !strings.Contains(grpc, want) {
			t.Errorf("grpc.go lacks %q:\n%s", want, grpc)
		}
	}

	server := readFile(t, filepath.Join(dir, "internal", "server", "server.go"))
	for _, want := range []string{
		"// kratos-kit:server-providers",
		"observability.NewTracerProvider,",
		`"github.com/example/demo-project/app/service/demo/internal/observability"`,
	} {
		if !strings.Contains(server, want) {
			t.Errorf("server.go lacks %q:\n%s", want, server)
		}
	}

	conf := readFile(t, filepath.Join(dir, "internal", "conf", "conf.proto"))
	for _, want := range []string{
		`import "service/demo/internal/conf/conf_auth.proto";`,
		`import "service/demo/internal/conf/conf_tracing.proto";`,
		"Auth auth = 4 [(buf.validate.field).required = true];",
		"Tracing tracing = 5 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("conf.proto lacks %q:\n%s", want, conf)
		}
	}

	config := readFile(t, filepath.Join(dir, "configs", "config.yaml"))
	for _, want := range []string{
		"auth:\n  # kratos-kit:config-data\n  secret: \"${AUTH_SECRET:}\"",
		"tracing:\n  # kratos-kit:config-data\n  service_name: \"${TRACING_SERVICE_NAME:demo}\"",
		"  sample_ratio: 1.0",
	} {
		if !strings.Contains(config, want) {
			t.Errorf("config.yaml lacks %q:\n%s", want, config)
		}
	}

	wire := readFile(t, filepath.Join(dir, "cmd", "wire.go"))
	for _, want := range []string{"authCfg *conf.Auth,", "tracingCfg *conf.Tracing,"} {
		if !strings.Contains(wire, want) {
			t.Errorf("wire.go lacks %q:\n%s", want, wire)
		}
	}
	main := readFile(t, filepath.Join(dir, "cmd", "main.go"))
	for _, want := range []string{"bc.Auth,", "bc.Tracing,"} {
		if !strings.Contains(main, want) {
			t.Errorf("main.go lacks %q:\n%s", want, main)
		}
	}

	for _, rel := range []string{
		"internal/server/auth.go",
		"internal/server/logging.go",
		"internal/server/tracing.go",
		"internal/observability/tracing.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}

	// A second identical install is a no-op: the slot lines stay single.
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "component", "add", "demo", "logging", "tracing", "auth"); code != 0 {
		t.Fatalf("idempotent component add exit code = %d; stderr:\n%s", code, stderr)
	}
	grpc = readFile(t, filepath.Join(dir, "internal", "server", "grpc.go"))
	if got := strings.Count(grpc, "tracingMiddleware(tp),"); got != 1 {
		t.Errorf("tracing middleware appears %d times after reinstall, want 1", got)
	}

	// --check renders the seam fragments, so deleting one is drift.
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "list", "--check"); code != 0 {
		t.Fatalf("list --check after install = %d, want 0; stderr:\n%s", code, stderr)
	}
	edited := strings.Replace(grpc, "\t\t\ttracingMiddleware(tp),\n", "", 1)
	if err := os.WriteFile(filepath.Join(dir, "internal", "server", "grpc.go"), []byte(edited), 0o644); err != nil {
		t.Fatalf("write grpc.go: %v", err)
	}
	_, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "list", "--check")
	if code == 0 {
		t.Fatal("list --check passed after a middleware line was removed")
	}
	if !strings.Contains(stderr, "kratos-kit:middleware-tracing") {
		t.Errorf("stderr lacks the missing middleware seam:\n%s", stderr)
	}
}

// TestComponentAddMiddlewareInterface covers the interface layer: the same
// components install into http.go, and the service-only seams stay absent.
func TestComponentAddMiddlewareInterface(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	apptest.WriteFile(t, root, "buf.yaml", "version: v2\nmodules:\n  - path: app\n")
	runner := &apptest.FakeToolRunner{T: t, WriteArtifacts: true}
	catalog := &component.EmbeddedCatalog{}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "new", "demo", "--interface"); code != 0 {
		t.Fatalf("app new exit code = %d; stderr:\n%s", code, stderr)
	}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "component", "add", "demo", "auth", "logging", "tracing"); code != 0 {
		t.Fatalf("component add exit code = %d; stderr:\n%s", code, stderr)
	}

	dir := filepath.Join(root, "app", "interface", "demo")
	http := readFile(t, filepath.Join(dir, "internal", "server", "http.go"))
	assertInOrder(t, http,
		"recovery.Recovery()",
		"tracingMiddleware(tp)",
		"loggingMiddleware(logger)",
		"authMiddleware(authCfg)",
		"validation.Middleware()",
	)
	if _, err := os.Stat(filepath.Join(dir, "internal", "server", "grpc.go")); err == nil {
		t.Fatal("interface install created the service-only grpc.go")
	}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "list", "--check"); code != 0 {
		t.Fatalf("list --check after interface install = %d, want 0; stderr:\n%s", code, stderr)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func assertInOrder(t *testing.T, content string, wants ...string) {
	t.Helper()
	last := -1
	for _, want := range wants {
		idx := strings.Index(content, want)
		if idx < 0 {
			t.Fatalf("content lacks %q:\n%s", want, content)
		}
		if idx <= last {
			t.Fatalf("%q is out of order in:\n%s", want, content)
		}
		last = idx
	}
}
