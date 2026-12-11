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
// required message fields, the address min_len rule, and the database pool
// bounds carried over from the layout's conf.proto.
func TestAppNewConfValidationRules(t *testing.T) {
	cases := []struct {
		layer  string
		fields []string
		absent []string
	}{
		{
			layer: layerService,
			fields: []string{
				"package demo.conf.v1;",
				"Server server = 1 [(buf.validate.field).required = true];",
				"Data data = 2 [(buf.validate.field).required = true];",
				"ServerGRPC grpc = 1 [(buf.validate.field).required = true];",
				"string address = 2 [(buf.validate.field).string.min_len = 1];",
				"// kratos-kit:conf-fields",
				"// kratos-kit:conf-imports",
			},
			absent: []string{"Database", "max_open_conns", "driver"},
		},
		{
			layer: layerInterface,
			fields: []string{
				"package demo.conf.v1;",
				"Server server = 1 [(buf.validate.field).required = true];",
				"ServerHTTP http = 1 [(buf.validate.field).required = true];",
				"string address = 2 [(buf.validate.field).string.min_len = 1];",
				"Data data = 2 [(buf.validate.field).required = true];",
			},
			absent: []string{"Database", "message Clients", "Clients clients = ", "GRPC"},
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
			for _, absent := range tc.absent {
				assertNotContains(t, confProto, absent)
			}
			validate := mustRead(t, filepath.Join(root, "app", tc.layer, "demo", "internal", "conf", "validate.go"))
			assertContains(t, validate, "func (b *Bootstrap) Validate() error {")
			assertContains(t, validate, "protovalidate.Validate(b)")
		})
	}
}

// TestAppNewServerMatchesReferenceShape pins the transport wiring to the
// layout reference apps: conf getters feed the server options, the layer's
// timeout helper is used, errors panic instead of falling back, and the
// protovalidate middleware is installed.
func TestAppNewServerMatchesReferenceShape(t *testing.T) {
	cases := []struct {
		layer     string
		file      string
		want      []string
		notWanted []string
	}{
		{
			layer: layerService,
			file:  "internal/server/grpc.go",
			want: []string{
				"func NewGRPCServer(c *conf.Server, svc *service.DemoService) *grpc.Server {",
				"gc := c.GetGrpc()",
				"gc.GRPCTimeout()",
				"grpc.Address(gc.Address)",
				"grpc.Network(gc.Network)",
				"grpc.Timeout(timeout)",
				"recovery.Recovery()",
				"validation.Middleware()",
				"v1.RegisterDemoServer(srv, svc)",
			},
			notWanted: []string{"bootstrap != nil", "conf.Duration"},
		},
		{
			layer: layerInterface,
			file:  "internal/server/http.go",
			want: []string{
				"func NewHTTPServer(c *conf.Server, svc *service.DemoService) *http.Server {",
				"hc := c.GetHttp()",
				"hc.HTTPTimeout()",
				"http.Address(hc.Address)",
				"http.Network(hc.Network)",
				"http.Timeout(timeout)",
				"recovery.Recovery()",
				"validation.Middleware()",
				"v1.RegisterDemoHTTPServer(srv, svc)",
			},
			notWanted: []string{"bootstrap != nil", "conf.Duration"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := newTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}
			server := mustRead(t, filepath.Join(root, "app", tc.layer, "demo", tc.file))
			for _, want := range tc.want {
				assertContains(t, server, want)
			}
			for _, notWanted := range tc.notWanted {
				assertNotContains(t, server, notWanted)
			}

			helpers := mustRead(t, filepath.Join(root, "app", tc.layer, "demo", "internal", "conf", "helpers.go"))
			if tc.layer == layerService {
				assertContains(t, helpers, "func (s *ServerGRPC) GRPCTimeout() (time.Duration, error) {")
				assertNotContains(t, helpers, "ConnLifetime")
				assertNotContains(t, helpers, "Database")
			} else {
				assertContains(t, helpers, "func (s *ServerHTTP) HTTPTimeout() (time.Duration, error) {")
				assertNotContains(t, helpers, "ConnLifetime")
				assertNotContains(t, helpers, "Database")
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
			newApp:         "func newApp(logger *slog.Logger, gs *kgrpc.Server, _ *data.Data) *kratos.App {",
			serverProvider: "var ProviderSet = wire.NewSet(NewGRPCServer)",
		},
		{
			layer:          layerInterface,
			newApp:         "func newApp(logger *slog.Logger, hs *khttp.Server, _ *data.Data) *kratos.App {",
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
			assertContains(t, wire, "newApp))")

			server := mustRead(t, filepath.Join(appDir, "internal", "server", "server.go"))
			assertContains(t, server, tc.serverProvider)
			assertNotContains(t, server, "NewApp")
			assertNotContains(t, server, "kratos")

			data := mustRead(t, filepath.Join(appDir, "internal", "data", "data.go"))
			assertContains(t, data, "var ProviderSet = wire.NewSet(")
			assertContains(t, data, "// kratos-kit:providers")
			assertNotContains(t, data, "PingRepo")
			assertMissing(t, appDir, "internal/biz/repo.go")

			bizFile := mustRead(t, filepath.Join(appDir, "internal", "biz", "demo.go"))
			assertNotContains(t, bizFile, "PingRepo")
			assertContains(t, bizFile, "func (uc *DemoUsecase) Ping(_ context.Context, msg string) string { return msg }")

			// Both layers register the generated gRPC unimplemented server: the
			// project-level buf template always generates gRPC for app protos.
			serviceFile := mustRead(t, filepath.Join(appDir, "internal", "service", "demo.go"))
			assertContains(t, serviceFile, "v1.UnimplementedDemoServer")
			if tc.layer == layerInterface {
				// The interface data.go is a minimal assembly file with no Data
				// config import; gen data owns the real downstream assembly.
				assertNotContains(t, data, "internal/conf")
			}
		})
	}
}
