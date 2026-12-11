package app

import (
	"path/filepath"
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

	assertFile(t, root, "app/interface/demo/Makefile", "include ../../../Makefile.svc\n")

	proto := mustRead(t, filepath.Join(root, "api", "demo", "v1", "demo.proto"))
	assertContains(t, proto, `import "google/api/annotations.proto";`)
	assertContains(t, proto, "service Demo {")
	assertContains(t, proto, "// perm: public")
	assertContains(t, proto, `option (google.api.http) = {get: "/v1/demo/ping"};`)

	main := mustRead(t, filepath.Join(root, "app", "interface", "demo", "cmd", "main.go"))
	assertContains(t, main, `env.NewSource("DEMO_")`)
	assertContains(t, main, "wireApp(")
	assertContains(t, main, "// kratos-kit:composition-root")
	assertContains(t, main, "bc.Server, logger")
	assertContains(t, main, "bc.Validate()")
	assertNotContains(t, main, "bootstrap.Data")

	config := mustRead(t, filepath.Join(root, "app", "interface", "demo", "configs", "config.yaml"))
	assertContains(t, config, "server:\n  http:\n")
	assertContains(t, config, "address: 0.0.0.0:8080")
	assertNotContains(t, config, "data:")
	assertNotContains(t, config, "grpc:")
	assertNotContains(t, config, "clients:")

	confProto := mustRead(t, filepath.Join(root, "app", "interface", "demo", "internal", "conf", "conf.proto"))
	assertContains(t, confProto, "ServerHTTP http = 1 [(buf.validate.field).required = true];")
	assertContains(t, confProto, "package demo.conf.v1;")
	assertContains(t, confProto, "Data data = 2 [(buf.validate.field).required = true];")
	assertContains(t, confProto, "// kratos-kit:conf-fields")
	assertNotContains(t, confProto, "message Clients")
	assertNotContains(t, confProto, "Clients clients = ")
	assertNotContains(t, confProto, "GRPC")

	httpServer := mustRead(t, filepath.Join(root, "app", "interface", "demo", "internal", "server", "http.go"))
	assertContains(t, httpServer, "v1.RegisterDemoHTTPServer(srv, svc)")
	assertContains(t, httpServer, `srv.HandleFunc("/healthz"`)
	assertContains(t, httpServer, "validation.Middleware()")
	assertContains(t, httpServer, `hc.HTTPTimeout()`)
	assertContains(t, httpServer, "http.StatusOK")

	compose := mustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	assertContains(t, compose, "image: demo-project/demo:dev")
	assertContains(t, compose, "restart: unless-stopped")
	assertContains(t, compose, `"8080:8080"`)
	assertContains(t, compose, `test: ["CMD", "curl", "-fsS", "http://127.0.0.1:8080/healthz"]`)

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
