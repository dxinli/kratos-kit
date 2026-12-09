package app

import (
	"path/filepath"
	"testing"
)

func TestNewRequiresExactlyOneLayer(t *testing.T) {
	newTestProject(t, "github.com/example/demo-project")

	t.Run("missing layer", func(t *testing.T) {
		_, stderr, code := run(t, "new", "demo")
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "--service")
		assertContains(t, stderr, "--interface")
	})

	t.Run("both layers", func(t *testing.T) {
		_, stderr, code := run(t, "new", "demo", "--service", "--interface")
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "mutually exclusive")
	})
}

func TestNewRejectsIrrelevantPortFlags(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"service with http port", []string{"new", "demo", "--service", "--http-port", "8081"}, "--http-port"},
		{"interface with grpc port", []string{"new", "demo", "--interface", "--grpc-port", "9001"}, "--grpc-port"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newTestProject(t, "github.com/example/demo-project")
			_, stderr, code := run(t, tc.args...)
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			assertContains(t, stderr, tc.want)
		})
	}
}

func TestNewRejectsInvalidName(t *testing.T) {
	newTestProject(t, "github.com/example/demo-project")

	_, stderr, code := run(t, "new", "Bad_Name", "--service")
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	assertContains(t, stderr, "invalid app name")
	assertContains(t, stderr, "^[a-z][a-z0-9-]*$")
	assertMissing(t, mustGetwd(t), "app/service/Bad_Name")
}

// TestAppNewConfValidationRules pins the buf.validate rules in the skeleton:
// required message fields plus the address min_len rule carried over from the
// spec, for both layers.
func TestAppNewConfValidationRules(t *testing.T) {
	cases := []struct {
		layer  string
		fields []string
	}{
		{
			layer: layerService,
			fields: []string{
				"Server server = 1 [(buf.validate.field).required = true];",
				"Data data = 2 [(buf.validate.field).required = true];",
				"GRPC grpc = 1 [(buf.validate.field).required = true];",
				"Database database = 1 [(buf.validate.field).required = true];",
				"string address = 2 [(buf.validate.field).string.min_len = 1];",
				"string driver = 1 [(buf.validate.field).string.min_len = 1];",
				"string source = 2 [(buf.validate.field).string.min_len = 1];",
			},
		},
		{
			layer: layerInterface,
			fields: []string{
				"Server server = 1 [(buf.validate.field).required = true];",
				"HTTP http = 1 [(buf.validate.field).required = true];",
				"string address = 2 [(buf.validate.field).string.min_len = 1];",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}
			confProto := mustRead(t, filepath.Join(root, "app", tc.layer, "demo", "internal", "conf", "conf.proto"))
			for _, field := range tc.fields {
				assertContains(t, confProto, field)
			}
		})
	}
}

// TestAppNewWireComposition pins the composition root shared by both layers:
// newApp lives in cmd/main.go and consumes *data.Data, so data.ProviderSet stays
// in the wire graph without a placeholder Repo interface owned by biz.
func TestAppNewWireComposition(t *testing.T) {
	cases := []struct {
		layer          string
		newApp         string
		serverProvider string
	}{
		{
			layer:          layerService,
			newApp:         "func newApp(grpcServer *grpc.Server, _ *data.Data, logger *slog.Logger) *kratos.App {",
			serverProvider: "var ProviderSet = wire.NewSet(NewGRPCServer)",
		},
		{
			layer:          layerInterface,
			newApp:         "func newApp(httpServer *khttp.Server, _ *data.Data, logger *slog.Logger) *kratos.App {",
			serverProvider: "var ProviderSet = wire.NewSet(NewHTTPServer)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}
			appDir := filepath.Join(root, "app", tc.layer, "demo")

			main := mustRead(t, filepath.Join(appDir, "cmd", "main.go"))
			assertContains(t, main, tc.newApp)

			wire := mustRead(t, filepath.Join(appDir, "cmd", "wire.go"))
			assertContains(t, wire, "newApp,")

			server := mustRead(t, filepath.Join(appDir, "internal", "server", "server.go"))
			assertContains(t, server, tc.serverProvider)
			assertNotContains(t, server, "NewApp")
			assertNotContains(t, server, "kratos")

			data := mustRead(t, filepath.Join(appDir, "internal", "data", "data.go"))
			assertContains(t, data, "var ProviderSet = wire.NewSet(NewData)")
			assertNotContains(t, data, "PingRepo")
			assertMissing(t, appDir, "internal/biz/repo.go")

			ping := mustRead(t, filepath.Join(appDir, "internal", "biz", "ping.go"))
			assertNotContains(t, ping, "PingRepo")
			assertContains(t, ping, `return "pong", nil`)

			// The service layer overlays internal/service/ping.go so the generated
			// gRPC registration target embeds the unimplemented server; the
			// interface layer registers only the HTTP server.
			servicePing := mustRead(t, filepath.Join(appDir, "internal", "service", "ping.go"))
			if tc.layer == layerService {
				assertContains(t, servicePing, "v1.UnimplementedDemoServiceServer")
			} else {
				assertNotContains(t, servicePing, "Unimplemented")
				// The interface data.go is a minimal assembly file with no Data
				// config import; gen data owns the real assembly.
				assertNotContains(t, data, "internal/conf")
			}
		})
	}
}
