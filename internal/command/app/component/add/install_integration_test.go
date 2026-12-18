package add_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/tool"
)

const (
	layerService   = "service"
	layerInterface = "interface"
)

// TestComponentAddPostgresBuilds installs postgres into a generated service
// app with the production runner and proves the project still builds: the
// shared conf.proto seams, the Database message, the data assembly and the
// pgx dependency all compile together. It skips with an explicit reason when
// buf, wire or the module cache are unavailable.
func TestComponentAddPostgresBuilds(t *testing.T) {
	for _, bin := range []string{"buf", "wire", "protoc-gen-go", "protoc-gen-go-grpc"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is not in PATH; run `make setup` to install the generation tools", bin)
		}
	}

	root := t.TempDir()
	defer func() {}()

	t.Chdir(root)
	writeFixtureFiles(t, root, layerService)

	if _, err := tool.ResolveWire(root); err != nil {
		t.Skipf("wire is unavailable: %v; run `make setup`", err)
	}
	t.Setenv("GOFLAGS", "-mod=mod")
	if out, err := runCommand(t, root, "go", "mod", "download", "all"); err != nil {
		t.Skipf("required module dependencies unavailable (offline module cache?): %v\n%s", err, out)
	}
	// go tool wire type-checks the tool module itself; tidy records the
	// sums wire needs before any generation runs.
	if out, err := runCommand(t, root, "go", "mod", "tidy"); err != nil {
		t.Skipf("go mod tidy unavailable (offline module cache?): %v\n%s", err, out)
	}
	if out, err := runCommand(t, root, "buf", "dep", "update"); err != nil {
		t.Skipf("buf dependencies unavailable (offline?): %v\n%s", err, out)
	}

	if _, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{},
		"new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	stdout, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres")
	if code != 0 {
		if looksLikeMissingDependencies(stderr) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(stderr))
		}
		t.Fatalf("component add exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	dir := filepath.Join(root, "app", "service", "demo")
	for _, rel := range []string{
		"internal/data/postgres.go",
		"internal/conf/conf_postgres.proto",
		"internal/conf/conf_postgres.pb.go",
		"internal/data/data.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s after install: %v", rel, err)
		}
	}
	helpers, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "helpers.go"))
	if err != nil {
		t.Fatalf("read helpers.go: %v", err)
	}
	if !strings.Contains(string(helpers), "func (c *Database) ConnLifetime() (time.Duration, error) {") {
		t.Fatalf("helpers.go lacks the postgres conf-helpers fragment:\n%s", helpers)
	}
	shared, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read conf.proto: %v", err)
	}
	for _, want := range []string{
		"import \"service/demo/internal/conf/conf_postgres.proto\";",
		"Database database = 1 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("conf.proto lacks %q after install:\n%s", want, shared)
		}
	}

	if out, err := runCommand(t, root, "go", "build", "./..."); err != nil {
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("go build ./... failed after install:\n%s", out)
	}
}

// writeFixtureFiles writes a fixture project like a layout-provided one:
// project metadata, project-level buf templates, a buf module rooted at app
// (so component imports are service-relative) and the deps the generated app
// and its components need. The interface layer's api proto carries a
// google.api.http rule, so its fixture mirrors writeIntegrationFixture: the
// googleapis buf dep and the HTTP plugin are added only for that layer.
func writeFixtureFiles(t *testing.T, root, layer string) {
	t.Helper()
	apptest.WriteFile(t, root, "go.mod", `module github.com/example/fixture

go 1.27.4

require (
	buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go v1.36.12-20260825204119-511051f7f437.2
	buf.build/go/protovalidate v1.4.1
	github.com/go-kratos/kratos/v3 v3.0.0
	github.com/google/wire v0.7.0
	github.com/jackc/pgx/v5 v5.7.1
	google.golang.org/genproto/googleapis/api v0.0.0-20260819154853-08b0e4226688
	google.golang.org/grpc v1.85.0
	google.golang.org/protobuf v1.36.12
)

require (
	// Dependencies of the go.mod tool directive; the main module records them
	// so go tool -n wire does not ask for a go.mod update.
	github.com/google/subcommands v1.2.0 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	golang.org/x/mod v0.20.0 // indirect
	golang.org/x/sync v0.8.0 // indirect
	golang.org/x/tools v0.24.1 // indirect
)

tool github.com/google/wire/cmd/wire
`)
	apptest.WriteFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"fixture\"\n")
	// A buf module rooted at app keeps component proto imports
	// service/<name>/internal/conf/conf_<component>.proto.
	deps := "  - buf.build/bufbuild/protovalidate\n"
	if layer == layerInterface {
		// The interface proto carries google.api.http for its HTTP rule;
		// the buf module must resolve that import from the registry.
		deps += "  - buf.build/googleapis/googleapis\n"
	}
	apptest.WriteFile(t, root, "buf.yaml", `version: v2
modules:
  - path: api
  - path: app
deps:
`+deps+`lint:
  use:
    - STANDARD
  except:
    - PACKAGE_DIRECTORY_MATCH
    - SERVICE_SUFFIX
    - ENUM_VALUE_PREFIX
breaking:
  use:
    - FILE
`)
	// buf dep update rejects a module with no proto files; the placeholders
	// sit inside their modules and never reach the generated sources.
	apptest.WriteFile(t, root, "app/placeholder.proto", `syntax = "proto3";

package fixture.conf.v1;

option go_package = "github.com/example/fixture/app/placeholder/v1;placeholder";
`)
	apptest.WriteFile(t, root, "api/placeholder_api.proto", `syntax = "proto3";

package fixture.v1;

option go_package = "github.com/example/fixture/api/placeholder/v1;placeholder";
`)
	gen := `version: v2
inputs:
  - directory: api
plugins:
  - local: protoc-gen-go
    out: api
    opt: paths=source_relative
  - local: protoc-gen-go-grpc
    out: api
    opt: paths=source_relative
`
	if layer == layerInterface {
		// The interface proto carries google.api.http; the HTTP plugin writes
		// into the same api directory as its gRPC siblings.
		gen += `  - local: protoc-gen-go-http
    out: api
    opt: paths=source_relative
`
	}
	apptest.WriteFile(t, root, "buf.gen.yaml", gen)
	apptest.WriteFile(t, root, "buf.gen.config.yaml", `version: v2
inputs:
  - directory: app
plugins:
  - local: protoc-gen-go
    out: app
    opt: paths=source_relative
`)
}

// TestComponentAddRedisServiceBuilds installs redis into a generated service
// app with the production runner and proves the project still builds: the
// Redis message, the data assembly and the go-redis dependency compile
// together. It skips with an explicit reason when tools or the module cache
// are unavailable.
func TestComponentAddRedisServiceBuilds(t *testing.T) {
	for _, bin := range []string{"buf", "wire", "protoc-gen-go"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is not in PATH; run `make setup` to install the generation tools", bin)
		}
	}

	root := t.TempDir()
	t.Chdir(root)
	writeFixtureFiles(t, root, layerService)

	if _, err := tool.ResolveWire(root); err != nil {
		t.Skipf("wire is unavailable: %v; run `make setup`", err)
	}
	t.Setenv("GOFLAGS", "-mod=mod")
	if out, err := runCommand(t, root, "go", "mod", "download", "all"); err != nil {
		t.Skipf("required module dependencies unavailable (offline module cache?): %v\n%s", err, out)
	}
	if out, err := runCommand(t, root, "go", "mod", "tidy"); err != nil {
		t.Skipf("go mod tidy unavailable (offline module cache?): %v\n%s", err, out)
	}
	if out, err := runCommand(t, root, "buf", "dep", "update"); err != nil {
		t.Skipf("buf dependencies unavailable (offline?): %v\n%s", err, out)
	}

	if _, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{},
		"new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	stdout, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{},
		"component", "add", "demo", "redis")
	if code != 0 {
		if looksLikeMissingDependencies(stderr) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(stderr))
		}
		t.Fatalf("component add exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	dir := filepath.Join(root, "app", "service", "demo")
	for _, rel := range []string{
		"internal/data/redis.go",
		"internal/conf/conf_redis.proto",
		"internal/conf/conf_redis.pb.go",
		"internal/data/data.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s after install: %v", rel, err)
		}
	}
	shared, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read conf.proto: %v", err)
	}
	for _, want := range []string{
		"import \"service/demo/internal/conf/conf_redis.proto\";",
		"Redis redis = 2 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("conf.proto lacks %q after install:\n%s", want, shared)
		}
	}
	config, err := os.ReadFile(filepath.Join(dir, "configs", "config.yaml"))
	if err != nil {
		t.Fatalf("read config.yaml: %v", err)
	}
	for _, want := range []string{"DEMO_DATA_REDIS_ADDR", `"${DATA_REDIS_ADDR:127.0.0.1:6379}"`} {
		if !strings.Contains(string(config), want) {
			t.Errorf("config.yaml lacks %q after install:\n%s", want, config)
		}
	}

	if out, err := runCommand(t, root, "go", "build", "./..."); err != nil {
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("go build ./... failed after install:\n%s", out)
	}
}

// TestComponentAddRedisInterfaceBuilds is the layer-matrix half: the same
// install into an interface app, whose skeleton carries HTTP-only config and
// a different wire stub, still yields a building project.
func TestComponentAddRedisInterfaceBuilds(t *testing.T) {
	for _, bin := range integrationTools(layerInterface) {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is not in PATH; run `make setup` to install the generation tools", bin)
		}
	}

	root := t.TempDir()
	t.Chdir(root)
	writeFixtureFiles(t, root, layerInterface)

	if _, err := tool.ResolveWire(root); err != nil {
		t.Skipf("wire is unavailable: %v; run `make setup`", err)
	}
	t.Setenv("GOFLAGS", "-mod=mod")
	if out, err := runCommand(t, root, "go", "mod", "download", "all"); err != nil {
		t.Skipf("required module dependencies unavailable (offline module cache?): %v\n%s", err, out)
	}
	if out, err := runCommand(t, root, "go", "mod", "tidy"); err != nil {
		t.Skipf("go mod tidy unavailable (offline module cache?): %v\n%s", err, out)
	}
	if out, err := runCommand(t, root, "buf", "dep", "update"); err != nil {
		t.Skipf("buf dependencies unavailable (offline?): %v\n%s", err, out)
	}

	if _, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{},
		"new", "demo", "--interface"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	stdout, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{},
		"component", "add", "demo", "redis")
	if code != 0 {
		if looksLikeMissingDependencies(stderr) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(stderr))
		}
		t.Fatalf("component add exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	dir := filepath.Join(root, "app", "interface", "demo")
	for _, rel := range []string{
		"internal/data/redis.go",
		"internal/conf/conf_redis.proto",
		"internal/conf/conf_redis.pb.go",
		"internal/data/data.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s after install: %v", rel, err)
		}
	}
	shared, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read conf.proto: %v", err)
	}
	for _, want := range []string{
		"import \"interface/demo/internal/conf/conf_redis.proto\";",
		"Redis redis = 2 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("conf.proto lacks %q after install:\n%s", want, shared)
		}
	}
	config, err := os.ReadFile(filepath.Join(dir, "configs", "config.yaml"))
	if err != nil {
		t.Fatalf("read config.yaml: %v", err)
	}
	for _, want := range []string{"DEMO_DATA_REDIS_ADDR", `"${DATA_REDIS_ADDR:127.0.0.1:6379}"`} {
		if !strings.Contains(string(config), want) {
			t.Errorf("config.yaml lacks %q after install:\n%s", want, config)
		}
	}

	if out, err := runCommand(t, root, "go", "build", "./..."); err != nil {
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("go build ./... failed after install:\n%s", out)
	}
}

// TestComponentAddAdminBuilds installs postgres and logging into a generated
// admin app with the production runner and proves the admin-relative proto
// import, gRPC server seams and build all work exactly like service.
func TestComponentAddAdminBuilds(t *testing.T) {
	for _, bin := range []string{"buf", "wire", "protoc-gen-go", "protoc-gen-go-grpc"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is not in PATH; run `make setup` to install the generation tools", bin)
		}
	}

	root := t.TempDir()
	t.Chdir(root)
	writeFixtureFiles(t, root, "admin")

	if _, err := tool.ResolveWire(root); err != nil {
		t.Skipf("wire is unavailable: %v; run `make setup`", err)
	}
	t.Setenv("GOFLAGS", "-mod=mod")
	if out, err := runCommand(t, root, "go", "mod", "download", "all"); err != nil {
		t.Skipf("required module dependencies unavailable (offline module cache?): %v\n%s", err, out)
	}
	if out, err := runCommand(t, root, "go", "mod", "tidy"); err != nil {
		t.Skipf("go mod tidy unavailable (offline module cache?): %v\n%s", err, out)
	}
	if out, err := runCommand(t, root, "buf", "dep", "update"); err != nil {
		t.Skipf("buf dependencies unavailable (offline?): %v\n%s", err, out)
	}

	if _, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{},
		"new", "demo", "--admin"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	stdout, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres", "logging")
	if code != 0 {
		if looksLikeMissingDependencies(stderr) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(stderr))
		}
		t.Fatalf("component add exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	dir := filepath.Join(root, "app", "admin", "demo")
	shared, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read conf.proto: %v", err)
	}
	for _, want := range []string{
		"import \"admin/demo/internal/conf/conf_postgres.proto\";",
		"Database database = 1 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("conf.proto lacks %q after admin install:\n%s", want, shared)
		}
	}
	grpc, err := os.ReadFile(filepath.Join(dir, "internal", "server", "grpc.go"))
	if err != nil {
		t.Fatalf("read grpc.go: %v", err)
	}
	if !strings.Contains(string(grpc), "loggingMiddleware(logger),") {
		t.Errorf("grpc.go lacks the logging middleware after admin install:\n%s", grpc)
	}
	if out, err := runCommand(t, root, "go", "build", "./..."); err != nil {
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("go build ./... failed after admin install:\n%s", out)
	}
}
