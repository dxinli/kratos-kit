package add_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/component"
)

// TestComponentAddInstallsPostgres installs postgres into a service app
// through the command, with the fake runner, and asserts the whole write set
// lands: component files, shared conf.proto seams, config.yaml data, wire
// params and the metadata entry.
func TestComponentAddInstallsPostgres(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	stdout, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t, WriteArtifacts: true}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres")
	if code != 0 {
		t.Fatalf("component add exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	dir := filepath.Join(root, "app", "service", "demo")
	type postgresFile struct {
		rel  string
		want string
	}
	for _, file := range []postgresFile{
		{rel: "internal/data/postgres.go", want: "package data"},
		{rel: "internal/conf/conf_postgres.proto", want: "message Database {"},
		{rel: "internal/conf/helpers.go", want: "func (c *Database) ConnLifetime() (time.Duration, error) {"},
	} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file.rel)))
		if err != nil {
			t.Errorf("component file %s missing after install: %v", file.rel, err)
			continue
		}
		if !strings.Contains(string(data), file.want) {
			t.Errorf("%s lacks %q after install:\n%s", file.rel, file.want, data)
		}
	}
	shared, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read conf.proto: %v", err)
	}
	for _, want := range []string{
		"import \"app/service/demo/internal/conf/conf_postgres.proto\";",
		"Database database = 1 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("conf.proto lacks %q after install:\n%s", want, shared)
		}
	}
	config, err := os.ReadFile(filepath.Join(dir, "configs", "config.yaml"))
	if err != nil {
		t.Fatalf("read config.yaml: %v", err)
	}
	for _, want := range []string{"DEMO_DATABASE_DSN", `"${DATABASE_DSN:}"`} {
		if !strings.Contains(string(config), want) {
			t.Errorf("config.yaml lacks %q after install:\n%s", want, config)
		}
	}
	wire, err := os.ReadFile(filepath.Join(dir, "cmd", "wire.go"))
	if err != nil {
		t.Fatalf("read wire.go: %v", err)
	}
	if !strings.Contains(string(wire), "dataCfg *conf.Data,") {
		t.Errorf("wire.go signature not extended after install:\n%s", wire)
	}
	metadata, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if !strings.Contains(string(metadata), "name = \"postgres\"") {
		t.Errorf("metadata lacks the postgres entry after install:\n%s", metadata)
	}
}

// TestComponentAddRejectsWrongLayer proves the command refuses a component
// whose layers exclude the app's layer, without writing.
func TestComponentAddRejectsWrongLayer(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	if _, stderr, code := apptest.Run(t, "new", "demo", "--interface"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	stdout, stderr, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres")
	if code == 0 {
		t.Fatalf("component add into interface app exit code = 0, want failure; stdout:\n%s", stdout)
	}
	if !strings.Contains(stderr, "does not allow the interface layer") {
		t.Errorf("stderr lacks the layer refusal:\n%s", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "app", "interface", "demo", "data", "postgres.go")); err == nil {
		t.Errorf("layer-refused install wrote component files")
	}
}

// TestComponentAddDryRun proves --dry-run prints the plan and writes nothing.
func TestComponentAddDryRun(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	stdout, _, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres", "--dry-run")
	if code != 0 {
		t.Fatalf("dry run exit code = %d, want 0; stdout:\n%s", code, stdout)
	}
	for _, want := range []string{"dry run for app demo (service)", "component postgres", "write internal/data/postgres.go"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("dry run plan lacks %q:\n%s", want, stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "app", "service", "demo", "data", "postgres.go")); err == nil {
		t.Errorf("dry run wrote component files")
	}
}

// TestComponentAddIdempotent proves repeated installs change nothing.
func TestComponentAddIdempotent(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if _, _, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres"); code != 0 {
		t.Fatalf("first install failed")
	}
	if _, _, code := apptest.RunWithCatalog(t, &apptest.FakeToolRunner{T: t}, &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres"); code != 0 {
		t.Fatalf("second install failed")
	}
	metadata, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if strings.Count(string(metadata), "name = \"postgres\"") != 1 {
		t.Errorf("repeated install duplicated the metadata entry:\n%s", metadata)
	}
}

// TestComponentAddAdminUsesServiceComponents proves the admin layer shares
// the service component matrix: data, codegen and middleware components
// install into app/admin/<name>, resolve admin-relative conf imports and patch
// the gRPC server seams.
func TestComponentAddAdminUsesServiceComponents(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	apptest.WriteFile(t, root, "buf.yaml", "version: v2\nmodules:\n  - path: app\n")
	runner := &apptest.FakeToolRunner{T: t, WriteArtifacts: true}
	catalog := &component.EmbeddedCatalog{}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "new", "demo", "--admin"); code != 0 {
		t.Fatalf("app new exit code = %d; stderr:\n%s", code, stderr)
	}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog,
		"component", "add", "demo", "postgres", "sqlc", "rocketmq", "logging"); code != 0 {
		t.Fatalf("component add exit code = %d; stderr:\n%s", code, stderr)
	}

	dir := filepath.Join(root, "app", "admin", "demo")
	for _, rel := range []string{
		"sqlc.yaml",
		"migrations/00001_init.sql",
		"internal/data/postgres.go",
		"internal/data/rocketmq.go",
		"internal/data/rocketmq_handlers.go",
		"internal/conf/conf_postgres.proto",
		"internal/conf/conf_rocketmq.proto",
		"internal/server/logging.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s after admin install: %v", rel, err)
		}
	}
	shared, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read conf.proto: %v", err)
	}
	for _, want := range []string{
		`import "admin/demo/internal/conf/conf_postgres.proto";`,
		`import "admin/demo/internal/conf/conf_rocketmq.proto";`,
		"Data data = 2 [(buf.validate.field).required = true];",
		"Database database = 1 [(buf.validate.field).required = true];",
		"RocketMQ rocketmq = 3 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("conf.proto lacks %q:\n%s", want, shared)
		}
	}
	grpc, err := os.ReadFile(filepath.Join(dir, "internal", "server", "grpc.go"))
	if err != nil {
		t.Fatalf("read grpc.go: %v", err)
	}
	for _, want := range []string{"loggingMiddleware(logger),", "logger *slog.Logger,"} {
		if !strings.Contains(string(grpc), want) {
			t.Errorf("grpc.go lacks %q:\n%s", want, grpc)
		}
	}
	main, err := os.ReadFile(filepath.Join(dir, "cmd", "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	for _, want := range []string{
		"// kratos-kit:app-params\n\trocketmqConsumer *data.RocketMQConsumer,",
		"// kratos-kit:app-servers\n\t\t\trocketmqConsumer,",
	} {
		if !strings.Contains(string(main), want) {
			t.Errorf("main.go lacks %q:\n%s", want, main)
		}
	}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "list", "--check"); code != 0 {
		t.Fatalf("list --check after admin install = %d, want 0; stderr:\n%s", code, stderr)
	}
}
