package new_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
)

func TestNewRequiresExactlyOneLayer(t *testing.T) {
	apptest.NewTestProject(t, "github.com/example/demo-project")

	t.Run("missing layer", func(t *testing.T) {
		_, stderr, code := apptest.Run(t, "new", "demo")
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		apptest.AssertContains(t, stderr, "--service")
		apptest.AssertContains(t, stderr, "--admin")
		apptest.AssertContains(t, stderr, "--interface")
	})

	for _, args := range [][]string{
		{"new", "demo", "--service", "--interface"},
		{"new", "demo", "--service", "--admin"},
		{"new", "demo", "--admin", "--interface"},
	} {
		t.Run("multiple layers "+strings.Join(args[2:], " "), func(t *testing.T) {
			_, stderr, code := apptest.Run(t, args...)
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			apptest.AssertContains(t, stderr, "mutually exclusive")
		})
	}
}

func TestNewRejectsIrrelevantPortFlags(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"service with http port", []string{"new", "demo", "--service", "--http-port", "8081"}, "--http-port"},
		{"admin with http port", []string{"new", "demo", "--admin", "--http-port", "8081"}, "--http-port"},
		{"interface with grpc port", []string{"new", "demo", "--interface", "--grpc-port", "9001"}, "--grpc-port"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			apptest.NewTestProject(t, "github.com/example/demo-project")
			_, stderr, code := apptest.Run(t, tc.args...)
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			apptest.AssertContains(t, stderr, tc.want)
		})
	}
}

func TestNewRejectsInvalidName(t *testing.T) {
	apptest.NewTestProject(t, "github.com/example/demo-project")

	_, stderr, code := apptest.Run(t, "new", "Bad_Name", "--service")
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	apptest.AssertContains(t, stderr, "invalid app name")
	apptest.AssertContains(t, stderr, "^[a-z][a-z0-9-]*$")
	apptest.AssertMissing(t, apptest.MustGetwd(t), "app/service/Bad_Name")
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
				"// kratos-kit:bootstrap-data",
				"ServerGRPC grpc = 1 [(buf.validate.field).required = true];",
				"string address = 2 [(buf.validate.field).string.min_len = 1];",
				"// kratos-kit:conf-messages",
				"// kratos-kit:conf-imports",
			},
			absent: []string{"Database", "max_open_conns", "driver", "Data data = 2", "message Data"},
		},
		{
			layer: layerAdmin,
			fields: []string{
				"package demo.conf.v1;",
				"Server server = 1 [(buf.validate.field).required = true];",
				"// kratos-kit:bootstrap-data",
				"ServerGRPC grpc = 1 [(buf.validate.field).required = true];",
				"string address = 2 [(buf.validate.field).string.min_len = 1];",
				"// kratos-kit:conf-messages",
				"// kratos-kit:conf-imports",
			},
			absent: []string{"Database", "max_open_conns", "driver", "Data data = 2", "message Data"},
		},
		{
			layer: layerInterface,
			fields: []string{
				"package demo.conf.v1;",
				"Server server = 1 [(buf.validate.field).required = true];",
				"ServerHTTP http = 1 [(buf.validate.field).required = true];",
				"string address = 2 [(buf.validate.field).string.min_len = 1];",
				"// kratos-kit:bootstrap-data",
				"// kratos-kit:conf-messages",
			},
			absent: []string{"Database", "message Clients", "Clients clients = ", "GRPC", "Data data = 2", "message Data"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := apptest.NewTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := apptest.Run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}
			confProto := apptest.MustRead(t, filepath.Join(root, "app", tc.layer, "demo", "internal", "conf", "conf.proto"))
			for _, field := range tc.fields {
				apptest.AssertContains(t, confProto, field)
			}
			for _, absent := range tc.absent {
				apptest.AssertNotContains(t, confProto, absent)
			}
			validate := apptest.MustRead(t, filepath.Join(root, "app", tc.layer, "demo", "internal", "conf", "validate.go"))
			apptest.AssertContains(t, validate, "func (b *Bootstrap) Validate() error {")
			apptest.AssertContains(t, validate, "protovalidate.Validate(b)")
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
				"func NewGRPCServer(",
				"c *conf.Server,",
				"svc *service.DemoService,",
				"// kratos-kit:server-params",
				"gc := c.GetGrpc()",
				"gc.GRPCTimeout()",
				"grpc.Address(gc.Address)",
				"grpc.Network(gc.Network)",
				"grpc.Timeout(timeout)",
				"recovery.Recovery()",
				"validationMiddleware()",
				"v1.RegisterDemoServer(srv, svc)",
			},
			notWanted: []string{"bootstrap != nil", "conf.Duration"},
		},
		{
			layer: layerAdmin,
			file:  "internal/server/grpc.go",
			want: []string{
				"func NewGRPCServer(",
				"c *conf.Server,",
				"svc *service.DemoService,",
				"// kratos-kit:server-params",
				"gc := c.GetGrpc()",
				"gc.GRPCTimeout()",
				"grpc.Address(gc.Address)",
				"grpc.Network(gc.Network)",
				"grpc.Timeout(timeout)",
				"recovery.Recovery()",
				"validationMiddleware()",
				"v1.RegisterDemoServer(srv, svc)",
			},
			notWanted: []string{"bootstrap != nil", "conf.Duration"},
		},
		{
			layer: layerInterface,
			file:  "internal/server/http.go",
			want: []string{
				"func NewHTTPServer(",
				"c *conf.Server,",
				"svc *service.DemoService,",
				"// kratos-kit:server-params",
				"hc := c.GetHttp()",
				"hc.HTTPTimeout()",
				"http.Address(hc.Address)",
				"http.Network(hc.Network)",
				"http.Timeout(timeout)",
				"recovery.Recovery()",
				"validationMiddleware()",
				"v1.RegisterDemoHTTPServer(srv, svc)",
			},
			notWanted: []string{"bootstrap != nil", "conf.Duration"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := apptest.NewTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := apptest.Run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}
			server := apptest.MustRead(t, filepath.Join(root, "app", tc.layer, "demo", tc.file))
			for _, want := range tc.want {
				apptest.AssertContains(t, server, want)
			}
			for _, notWanted := range tc.notWanted {
				apptest.AssertNotContains(t, server, notWanted)
			}

			validation := apptest.MustRead(t, filepath.Join(root, "app", tc.layer, "demo", "internal", "server", "validation.go"))
			apptest.AssertContains(t, validation, "func validationMiddleware() middleware.Middleware {")
			apptest.AssertContains(t, validation, "protovalidate.Validate(msg)")

			helpers := apptest.MustRead(t, filepath.Join(root, "app", tc.layer, "demo", "internal", "conf", "helpers.go"))
			if tc.layer != layerInterface {
				apptest.AssertContains(t, helpers, "func (s *ServerGRPC) GRPCTimeout() (time.Duration, error) {")
				apptest.AssertNotContains(t, helpers, "ConnLifetime")
				apptest.AssertNotContains(t, helpers, "Database")
			} else {
				apptest.AssertContains(t, helpers, "func (s *ServerHTTP) HTTPTimeout() (time.Duration, error) {")
				apptest.AssertNotContains(t, helpers, "ConnLifetime")
				apptest.AssertNotContains(t, helpers, "Database")
			}
		})
	}
}

// TestAppNewLifecycleSeams pins the service and admin main.go seams that let
// lifecycle-owning components join kratos.App: app-params at the end of
// newApp's parameter list and app-servers inside kratos.Server(...). Admin
// reuses the service template. Interface apps keep the compact skeleton
// without those seams.
func TestAppNewLifecycleSeams(t *testing.T) {
	for _, layer := range []string{"service", "admin"} {
		t.Run(layer, func(t *testing.T) {
			root := apptest.NewTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := apptest.Run(t, "new", "demo", "--"+layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}
			main := apptest.MustRead(t, filepath.Join(root, "app", layer, "demo", "cmd", "main.go"))
			for _, want := range []string{
				"func newApp(\n\tlogger *slog.Logger,\n\tgs *kgrpc.Server,\n\t_ *data.Data,\n\t// kratos-kit:app-params\n) *kratos.App {",
				"kratos.Server(\n\t\t\tgs,\n\t\t\t// kratos-kit:app-servers\n\t\t),",
			} {
				apptest.AssertContains(t, main, want)
			}
		})
	}

	t.Run("interface", func(t *testing.T) {
		root := apptest.NewTestProject(t, "github.com/example/demo-project")
		if _, stderr, code := apptest.Run(t, "new", "demo", "--interface"); code != 0 {
			t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
		}
		main := apptest.MustRead(t, filepath.Join(root, "app", "interface", "demo", "cmd", "main.go"))
		apptest.AssertNotContains(t, main, "kratos-kit:app-params")
		apptest.AssertNotContains(t, main, "kratos-kit:app-servers")
		apptest.AssertContains(t, main, "kratos.Server(hs),")
	})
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
			layer: layerService,
			newApp: `func newApp(
	logger *slog.Logger,
	gs *kgrpc.Server,
	_ *data.Data,
	// kratos-kit:app-params
) *kratos.App {`,
			serverProvider: "NewGRPCServer,",
		},
		{
			layer: layerAdmin,
			newApp: `func newApp(
	logger *slog.Logger,
	gs *kgrpc.Server,
	_ *data.Data,
	// kratos-kit:app-params
) *kratos.App {`,
			serverProvider: "NewGRPCServer,",
		},
		{
			layer:          layerInterface,
			newApp:         "func newApp(logger *slog.Logger, hs *khttp.Server, _ *data.Data) *kratos.App {",
			serverProvider: "NewHTTPServer,",
		},
	}
	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			root := apptest.NewTestProject(t, "github.com/example/demo-project")
			if _, stderr, code := apptest.Run(t, "new", "demo", "--"+tc.layer); code != 0 {
				t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
			}
			appDir := filepath.Join(root, "app", tc.layer, "demo")

			main := apptest.MustRead(t, filepath.Join(appDir, "cmd", "main.go"))
			apptest.AssertContains(t, main, tc.newApp)

			wire := apptest.MustRead(t, filepath.Join(appDir, "cmd", "wire.go"))
			apptest.AssertContains(t, wire, "newApp))")

			server := apptest.MustRead(t, filepath.Join(appDir, "internal", "server", "server.go"))
			apptest.AssertContains(t, server, tc.serverProvider)
			apptest.AssertContains(t, server, "// kratos-kit:server-providers")
			apptest.AssertNotContains(t, server, "NewApp")
			apptest.AssertNotContains(t, server, "github.com/go-kratos/kratos")

			data := apptest.MustRead(t, filepath.Join(appDir, "internal", "data", "data.go"))
			apptest.AssertContains(t, data, "var ProviderSet = wire.NewSet(")
			apptest.AssertContains(t, data, "// kratos-kit:providers")
			apptest.AssertNotContains(t, data, "PingRepo")
			apptest.AssertMissing(t, appDir, "internal/biz/repo.go")

			bizFile := apptest.MustRead(t, filepath.Join(appDir, "internal", "biz", "demo.go"))
			apptest.AssertNotContains(t, bizFile, "PingRepo")
			apptest.AssertContains(t, bizFile, "func (uc *DemoUsecase) Ping(_ context.Context, msg string) string { return msg }")

			// Both layers register the generated gRPC unimplemented server: the
			// project-level buf template always generates gRPC for app protos.
			serviceFile := apptest.MustRead(t, filepath.Join(appDir, "internal", "service", "demo.go"))
			apptest.AssertContains(t, serviceFile, "v1.UnimplementedDemoServer")
			if tc.layer == layerInterface {
				// The interface data.go is a minimal assembly file with no Data
				// config import; gen data owns the real downstream assembly.
				apptest.AssertNotContains(t, data, "internal/conf")
			}
		})
	}
}
