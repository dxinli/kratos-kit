package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewInterfaceGeneratesSkeleton(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := run(t, "new", "demo", "--interface")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr:\n%s", stderr)
	}

	assertContains(t, stdout, "App: demo")
	assertContains(t, stdout, "Layer: interface")
	assertContains(t, stdout, "Path: "+filepath.Join(root, "app", "interface", "demo"))
	assertContains(t, stdout, "Image: demo-project/demo:dev")
	assertContains(t, stdout, "Port: 8080")
	assertContains(t, stdout, "Next steps:")
	assertNotContains(t, stdout, "types")
	assertNotContains(t, stdout, "not implemented")

	assertFile(t, root, "app/interface/demo/Makefile", "include Makefile.svc\n")

	proto := mustRead(t, filepath.Join(root, "api", "demo", "v1", "demo.proto"))
	assertContains(t, proto, `import "google/api/annotations.proto";`)
	assertContains(t, proto, "service DemoService")
	assertContains(t, proto, `option (google.api.http) = { get: "/v1/demo/ping" };`)

	main := mustRead(t, filepath.Join(root, "app", "interface", "demo", "cmd", "main.go"))
	assertContains(t, main, `env.NewSource("DEMO_")`)
	assertContains(t, main, "wireApp(bootstrap.Server, logger)")
	assertNotContains(t, main, "bootstrap.Data")

	config := mustRead(t, filepath.Join(root, "app", "interface", "demo", "configs", "config.yaml"))
	assertContains(t, config, "server:\n  http:\n")
	assertContains(t, config, "address: 0.0.0.0:8080")
	assertNotContains(t, config, "data:")
	assertNotContains(t, config, "grpc:")
	assertNotContains(t, config, "clients:")

	confProto := mustRead(t, filepath.Join(root, "app", "interface", "demo", "internal", "conf", "conf.proto"))
	assertContains(t, confProto, "HTTP http = 1;")
	assertNotContains(t, confProto, "Data")
	assertNotContains(t, confProto, "Clients")
	assertNotContains(t, confProto, "GRPC")

	httpServer := mustRead(t, filepath.Join(root, "app", "interface", "demo", "internal", "server", "http.go"))
	assertContains(t, httpServer, "v1.RegisterDemoServiceHTTPServer(srv, ping)")
	assertContains(t, httpServer, `srv.Route("/").GET("/healthz"`)
	assertContains(t, httpServer, "http.StatusOK")

	compose := mustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	assertContains(t, compose, "image: demo-project/demo:dev")
	assertContains(t, compose, `"8080:8080"`)
	assertContains(t, compose, "curl -fsS http://127.0.0.1:8080/healthz")

	assertMissing(t, root, "app/interface/demo/migrations")
	assertMissing(t, root, "app/interface/demo/sqlc.yaml")
	assertMissing(t, root, "app/interface/demo/internal/data/queries")
}

func TestNewInterfaceUsesCustomHTTPPort(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := run(t, "new", "demo", "--interface", "--http-port", "8081")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "Port: 8081")
	compose := mustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	assertContains(t, compose, `"8081:8081"`)
	assertContains(t, compose, "http://127.0.0.1:8081/healthz")
	config := mustRead(t, filepath.Join(root, "app", "interface", "demo", "configs", "config.yaml"))
	assertContains(t, config, "0.0.0.0:8081")
}

// TestNewInterfaceSourceWriterDoesNotGenerateCompileArtifactsOrSQLC pins the
// split of responsibilities for the interface layer: the no-op runner leaves
// the source writer alone, so it never writes compiled outputs itself, and
// app new never runs sqlc or rewrites the project's buf configuration.
// Production compile artifacts are covered by the fake-runner runner tests.
func TestNewInterfaceSourceWriterDoesNotGenerateCompileArtifactsOrSQLC(t *testing.T) {
	root := newTestProject(t, "github.com/example/demo-project")
	const bufgen = "version: v2\nplugins: []\n"
	const bufconfig = "version: v2\nplugins:\n  - local: protoc-gen-go\n    out: gen\n"
	writeFile(t, root, "buf.gen.yaml", bufgen)
	writeFile(t, root, "buf.gen.config.yaml", bufconfig)

	if _, stderr, code := run(t, "new", "demo", "--interface"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, root, "buf.gen.yaml", bufgen)
	assertFile(t, root, "buf.gen.config.yaml", bufconfig)
	assertMissing(t, root, "app/interface/demo/internal/conf/conf.pb.go")
	assertMissing(t, root, "app/interface/demo/cmd/wire_gen.go")
	assertMissing(t, root, "sqlc.yaml")
	assertMissing(t, root, "app/interface/demo/sqlc.yaml")
	assertMissing(t, root, "app/interface/demo/internal/data/queries")

	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "queries" {
				t.Errorf("unexpected queries directory: %s", p)
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".pb.go") {
			t.Errorf("unexpected compile artifact: %s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk generated project: %v", err)
	}
}
