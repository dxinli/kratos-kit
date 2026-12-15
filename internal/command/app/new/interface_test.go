package new_test

import (
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
)

func TestNewInterfaceGeneratesSkeleton(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := apptest.Run(t, "new", "demo", "--interface")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr:\n%s", stderr)
	}

	apptest.AssertContains(t, stdout, "App: demo")
	apptest.AssertContains(t, stdout, "Layer: interface")
	apptest.AssertContains(t, stdout, "Path: "+filepath.Join(root, "app", "interface", "demo"))
	apptest.AssertContains(t, stdout, "Image: demo-project/demo:dev")
	apptest.AssertContains(t, stdout, "Port: 8080")
	apptest.AssertContains(t, stdout, "Next steps:")
	apptest.AssertNotContains(t, stdout, "types")
	apptest.AssertNotContains(t, stdout, "not implemented")

	apptest.AssertFile(t, root, "app/interface/demo/Makefile", "include ../../../Makefile.svc\n")

	proto := apptest.MustRead(t, filepath.Join(root, "api", "demo", "v1", "demo.proto"))
	apptest.AssertContains(t, proto, `import "google/api/annotations.proto";`)
	apptest.AssertContains(t, proto, "service Demo {")
	apptest.AssertContains(t, proto, "// perm: public")
	apptest.AssertContains(t, proto, `option (google.api.http) = {get: "/v1/demo/ping"};`)

	errorReason := apptest.MustRead(t, filepath.Join(root, "api", "demo", "v1", "error_reason.proto"))
	apptest.AssertContains(t, errorReason, "package demo.v1;")
	apptest.AssertContains(t, errorReason, `option go_package = "github.com/example/demo-project/api/demo/v1;v1";`)
	apptest.AssertContains(t, errorReason, "enum ErrorReason {")
	apptest.AssertContains(t, errorReason, "DEMO_UNSPECIFIED = 0;")
	apptest.AssertContains(t, errorReason, "接入层（BFF）")
	apptest.AssertNotContains(t, errorReason, "领域服务")

	main := apptest.MustRead(t, filepath.Join(root, "app", "interface", "demo", "cmd", "main.go"))
	apptest.AssertContains(t, main, `env.NewSource("DEMO_")`)
	apptest.AssertContains(t, main, "wireApp(")
	apptest.AssertContains(t, main, "// kratos-kit:composition-root")
	apptest.AssertContains(t, main, "bc.Server, logger")
	apptest.AssertContains(t, main, "bc.Validate()")
	apptest.AssertNotContains(t, main, "bootstrap.Data")

	config := apptest.MustRead(t, filepath.Join(root, "app", "interface", "demo", "configs", "config.yaml"))
	apptest.AssertContains(t, config, "server:\n  http:\n")
	apptest.AssertContains(t, config, "address: 0.0.0.0:8080")
	apptest.AssertNotContains(t, config, "data:")
	apptest.AssertNotContains(t, config, "grpc:")
	apptest.AssertNotContains(t, config, "clients:")

	confProto := apptest.MustRead(t, filepath.Join(root, "app", "interface", "demo", "internal", "conf", "conf.proto"))
	apptest.AssertContains(t, confProto, "ServerHTTP http = 1 [(buf.validate.field).required = true];")
	apptest.AssertContains(t, confProto, "package demo.conf.v1;")
	apptest.AssertNotContains(t, confProto, "Data data = 2")
	apptest.AssertNotContains(t, confProto, "message Data")
	apptest.AssertNotContains(t, confProto, "conf-fields")
	apptest.AssertContains(t, confProto, "// kratos-kit:bootstrap-data")
	apptest.AssertContains(t, confProto, "// kratos-kit:conf-messages")
	apptest.AssertNotContains(t, confProto, "message Clients")
	apptest.AssertNotContains(t, confProto, "Clients clients = ")
	apptest.AssertNotContains(t, confProto, "GRPC")

	httpServer := apptest.MustRead(t, filepath.Join(root, "app", "interface", "demo", "internal", "server", "http.go"))
	apptest.AssertContains(t, httpServer, "v1.RegisterDemoHTTPServer(srv, svc)")
	apptest.AssertContains(t, httpServer, `srv.HandleFunc("/healthz"`)
	apptest.AssertContains(t, httpServer, "validation.Middleware()")
	apptest.AssertContains(t, httpServer, `hc.HTTPTimeout()`)
	apptest.AssertContains(t, httpServer, "http.StatusOK")

	compose := apptest.MustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	apptest.AssertContains(t, compose, "image: demo-project/demo:dev")
	apptest.AssertContains(t, compose, "restart: unless-stopped")
	apptest.AssertContains(t, compose, `"8080:8080"`)
	apptest.AssertContains(t, compose, `test: ["CMD", "curl", "-fsS", "http://127.0.0.1:8080/healthz"]`)

	apptest.AssertMissing(t, root, "app/interface/demo/migrations")
	apptest.AssertMissing(t, root, "app/interface/demo/sqlc.yaml")
	apptest.AssertMissing(t, root, "app/interface/demo/internal/data/queries")
}

func TestNewInterfaceUsesCustomHTTPPort(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := apptest.Run(t, "new", "demo", "--interface", "--http-port", "8081")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	apptest.AssertContains(t, stdout, "Port: 8081")
	compose := apptest.MustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	apptest.AssertContains(t, compose, `"8081:8081"`)
	apptest.AssertContains(t, compose, "http://127.0.0.1:8081/healthz")
	config := apptest.MustRead(t, filepath.Join(root, "app", "interface", "demo", "configs", "config.yaml"))
	apptest.AssertContains(t, config, "0.0.0.0:8081")
}
