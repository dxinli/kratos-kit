package new_test

import (
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
)

func TestNewAdminGeneratesServiceShapedSkeleton(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	stdout, stderr, code := apptest.Run(t, "new", "demo", "--admin")
	if code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr:\n%s", stderr)
	}

	apptest.AssertContains(t, stdout, "App: demo")
	apptest.AssertContains(t, stdout, "Layer: admin")
	apptest.AssertContains(t, stdout, "Path: "+filepath.Join(root, "app", "admin", "demo"))
	apptest.AssertContains(t, stdout, "Port: 9000")

	appDir := filepath.Join(root, "app", "admin", "demo")
	apptest.AssertFile(t, root, "app/admin/demo/Makefile", "include ../../../Makefile.svc\n")

	main := apptest.MustRead(t, filepath.Join(appDir, "cmd", "main.go"))
	apptest.AssertContains(t, main, `"github.com/example/demo-project/app/admin/demo/internal/conf"`)
	apptest.AssertContains(t, main, `env.NewSource("DEMO_")`)

	confProto := apptest.MustRead(t, filepath.Join(appDir, "internal", "conf", "conf.proto"))
	apptest.AssertContains(t, confProto, `option go_package = "github.com/example/demo-project/app/admin/demo/internal/conf;conf";`)
	apptest.AssertContains(t, confProto, "ServerGRPC grpc = 1")
	apptest.AssertNotContains(t, confProto, "ServerHTTP")
	apptest.AssertNotContains(t, confProto, "Data data = 2")

	grpcServer := apptest.MustRead(t, filepath.Join(appDir, "internal", "server", "grpc.go"))
	apptest.AssertContains(t, grpcServer, "v1.RegisterDemoServer(srv, svc)")
	apptest.AssertContains(t, grpcServer, "// kratos-kit:server-params")

	config := apptest.MustRead(t, filepath.Join(appDir, "configs", "config.yaml"))
	apptest.AssertContains(t, config, "address: 0.0.0.0:9000")
	apptest.AssertNotContains(t, config, "data:")

	compose := apptest.MustRead(t, filepath.Join(root, "deploy", "compose", "services", "demo.yml"))
	apptest.AssertContains(t, compose, `"9000:9000"`)
	apptest.AssertContains(t, compose, "grpc_health_probe")

	dockerfile := apptest.MustRead(t, filepath.Join(root, "deploy", "docker", "demo.Dockerfile"))
	apptest.AssertContains(t, dockerfile, `RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/demo ./app/admin/demo/cmd`)

	metadata := apptest.MustRead(t, filepath.Join(root, "kratos-kit.toml"))
	apptest.AssertContains(t, metadata, "name = \"demo\"\nlayer = \"admin\"\nport = 9000")

	// Data backends remain component territory, exactly like service apps.
	apptest.AssertMissing(t, root, "app/admin/demo/migrations")
	apptest.AssertMissing(t, root, "app/admin/demo/sqlc.yaml")
	apptest.AssertMissing(t, root, "app/admin/demo/internal/data/queries")
}
