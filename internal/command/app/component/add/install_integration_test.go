package add_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// TestComponentAddRocketMQServiceBuilds installs rocketmq into a generated
// service app with the production runner and proves the project still builds:
// the RocketMQ config message, the envelope/producer data file, the on-demand
// Data message and the v5 client module compile together. It skips with an
// explicit reason when tools or the module cache are unavailable.
func TestComponentAddRocketMQServiceBuilds(t *testing.T) {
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
		"component", "add", "demo", "rocketmq")
	if code != 0 {
		if looksLikeMissingDependencies(stderr) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(stderr))
		}
		t.Fatalf("component add exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	dir := filepath.Join(root, "app", "service", "demo")
	for _, rel := range []string{
		"internal/data/rocketmq.go",
		"internal/data/rocketmq_handlers.go",
		"internal/conf/conf_rocketmq.proto",
		"internal/conf/conf_rocketmq.pb.go",
		"internal/data/data.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s after install: %v", rel, err)
		}
	}
	handlers, err := os.ReadFile(filepath.Join(dir, "internal", "data", "rocketmq_handlers.go"))
	if err != nil {
		t.Fatalf("read rocketmq_handlers.go: %v", err)
	}
	for _, want := range []string{
		"func NewRocketMQSubscriptions(",
		") []RocketMQSubscription",
	} {
		if !strings.Contains(string(handlers), want) {
			t.Errorf("rocketmq_handlers.go lacks %q after install:\n%s", want, handlers)
		}
	}
	if strings.Contains(string(handlers), "newRocketMQSubscriptions") {
		t.Errorf("rocketmq_handlers.go keeps the dead unexported stub after install:\n%s", handlers)
	}
	mainGo, err := os.ReadFile(filepath.Join(dir, "cmd", "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	for _, want := range []string{
		"// kratos-kit:app-params\n\trocketmqConsumer *data.RocketMQConsumer,",
		"// kratos-kit:app-servers\n\t\t\trocketmqConsumer,",
	} {
		if !strings.Contains(string(mainGo), want) {
			t.Errorf("main.go lacks %q after install:\n%s", want, mainGo)
		}
	}
	wireGen, err := os.ReadFile(filepath.Join(dir, "cmd", "wire_gen.go"))
	if err != nil {
		t.Fatalf("read wire_gen.go: %v", err)
	}
	for _, want := range []string{
		"data.NewRocketMQConsumer(",
		"data.NewRocketMQSubscriptions()",
	} {
		if !strings.Contains(string(wireGen), want) {
			t.Errorf("wire_gen.go lacks %q after install:\n%s", want, wireGen)
		}
	}
	shared, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read conf.proto: %v", err)
	}
	for _, want := range []string{
		"import \"service/demo/internal/conf/conf_rocketmq.proto\";",
		"message Data {",
		"Data data = 2 [(buf.validate.field).required = true];",
		"RocketMQ rocketmq = 3 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("conf.proto lacks %q after install:\n%s", want, shared)
		}
	}
	config, err := os.ReadFile(filepath.Join(dir, "configs", "config.yaml"))
	if err != nil {
		t.Fatalf("read config.yaml: %v", err)
	}
	for _, want := range []string{
		"DEMO_DATA_ROCKETMQ_*",
		`"${DATA_ROCKETMQ_ENDPOINT:127.0.0.1:8081}"`,
		`"${DATA_ROCKETMQ_ACCESS_KEY:}"`,
		`"${DATA_ROCKETMQ_ACCESS_SECRET:}"`,
	} {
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

	// Runtime behavior of the generated consumer against the in-package
	// push-consumer factory seam: validation, per-group start failure cleanup,
	// topic routing, ack/failure results, context cancellation and empty
	// subscriptions.
	runtimeTest := filepath.Join(dir, "internal", "data", "rocketmq_consumer_runtime_test.go")
	if err := os.WriteFile(runtimeTest, []byte(rocketMQConsumerRuntimeTest), 0o644); err != nil {
		t.Fatalf("write runtime test: %v", err)
	}
	if out, err := runCommand(t, dir, "go", "test", "./internal/data", "-count=1"); err != nil {
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("generated rocketmq consumer runtime tests failed:\n%s", out)
	}

	// Reinstalling over a hand-edited subscription stub keeps the edit.
	handEdit := string(handlers) + "\n// hand edit kept on reinstall\n"
	if err := os.WriteFile(filepath.Join(dir, "internal", "data", "rocketmq_handlers.go"), []byte(handEdit), 0o644); err != nil {
		t.Fatalf("edit rocketmq_handlers.go: %v", err)
	}
	if stdout, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{}, "component", "add", "demo", "rocketmq"); code != 0 {
		t.Fatalf("reinstall exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	reinstalled, err := os.ReadFile(filepath.Join(dir, "internal", "data", "rocketmq_handlers.go"))
	if err != nil {
		t.Fatalf("read rocketmq_handlers.go after reinstall: %v", err)
	}
	if string(reinstalled) != handEdit {
		t.Fatalf("reinstall overwrote the edited subscription stub:\n%s", reinstalled)
	}

	// A user adding a biz usecase parameter to the stub gets it injected by
	// wire through data.ProviderSet.
	withUsecase := strings.Replace(handEdit,
		"func NewRocketMQSubscriptions() []RocketMQSubscription {",
		"func NewRocketMQSubscriptions(uc *biz.DemoUsecase) []RocketMQSubscription {\n\t_ = uc", 1)
	withUsecase = strings.Replace(withUsecase, "package data\n",
		"package data\n\nimport \"github.com/example/fixture/app/service/demo/internal/biz\"\n", 1)
	if withUsecase == handEdit {
		t.Fatalf("stub lacks NewRocketMQSubscriptions:\n%s", handEdit)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal", "data", "rocketmq_handlers.go"), []byte(withUsecase), 0o644); err != nil {
		t.Fatalf("write stub with usecase: %v", err)
	}
	if err := tool.NewRunner().GenerateWire(tool.Request{
		ProjectRoot: root,
		AppDir:      "app/service/demo",
		ConfPath:    "app/service/demo/internal/conf",
	}); err != nil {
		t.Fatalf("wire after adding biz usecase param: %v", err)
	}
	wireGen, err = os.ReadFile(filepath.Join(dir, "cmd", "wire_gen.go"))
	if err != nil {
		t.Fatalf("read wire_gen.go after usecase param: %v", err)
	}
	if !strings.Contains(string(wireGen), "data.NewRocketMQSubscriptions(demoUsecase)") {
		t.Fatalf("wire_gen.go does not inject the biz usecase into subscriptions:\n%s", wireGen)
	}

	// Startup validation: missing or empty rocketmq config fails in
	// Bootstrap.Validate() before wire, without contacting a broker.
	bin := filepath.Join(t.TempDir(), "demo")
	if out, err := runCommand(t, dir, "go", "build", "-o", bin, "./cmd"); err != nil {
		t.Fatalf("go build demo binary failed:\n%s", out)
	}
	runApp := func(t *testing.T, args []string, env map[string]string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "DEMO_DATA_ROCKETMQ_") {
				continue
			}
			cmd.Env = append(cmd.Env, kv)
		}
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			t.Fatalf("app did not exit; startup validation did not run:\n%s", out)
		}
		if err == nil {
			t.Fatalf("app started with invalid rocketmq config:\n%s", out)
		}
		return string(out)
	}

	// Empty credentials from the checked-in config placeholders.
	if out := runApp(t, nil, nil); !strings.Contains(out, "must be at least 1 characters") {
		t.Fatalf("empty rocketmq credentials were not rejected:\n%s", out)
	}
	// Missing data.rocketmq section: Data is required by Bootstrap.
	serverOnly := filepath.Join(dir, "configs", "server-only.yaml")
	if err := os.WriteFile(serverOnly, []byte("server:\n  grpc:\n    network: tcp\n    address: 0.0.0.0:9000\n    timeout: 1s\n"), 0o644); err != nil {
		t.Fatalf("write server-only config: %v", err)
	}
	validCreds := map[string]string{
		"DEMO_DATA_ROCKETMQ_ACCESS_KEY":    "ak",
		"DEMO_DATA_ROCKETMQ_ACCESS_SECRET": "sk",
	}
	if out := runApp(t, []string{"-conf", "configs/server-only.yaml"}, validCreds); !strings.Contains(out, "validation error") {
		t.Fatalf("missing data.rocketmq was not rejected:\n%s", out)
	}
	// Explicitly empty endpoint overrides the local default and fails.
	emptyEndpoint := map[string]string{
		"DEMO_DATA_ROCKETMQ_ENDPOINT":      "",
		"DEMO_DATA_ROCKETMQ_ACCESS_KEY":    "ak",
		"DEMO_DATA_ROCKETMQ_ACCESS_SECRET": "sk",
	}
	if out := runApp(t, nil, emptyEndpoint); !strings.Contains(out, "must be at least 1 characters") {
		t.Fatalf("empty rocketmq endpoint was not rejected:\n%s", out)
	}

	// Composition with postgres and redis: Data fields 1/2/3, one data config
	// root and one set of seams still build through wire and go build.
	if stdout, stderr, code := apptest.RunWithCatalog(t, tool.NewRunner(), &component.EmbeddedCatalog{},
		"component", "add", "demo", "postgres", "redis"); code != 0 {
		if looksLikeMissingDependencies(stderr) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(stderr))
		}
		t.Fatalf("component add postgres redis exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	shared, err = os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read composed conf.proto: %v", err)
	}
	for _, want := range []string{
		"Database database = 1 [(buf.validate.field).required = true];",
		"Redis redis = 2 [(buf.validate.field).required = true];",
		"RocketMQ rocketmq = 3 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("composed conf.proto lacks %q:\n%s", want, shared)
		}
	}
	config, err = os.ReadFile(filepath.Join(dir, "configs", "config.yaml"))
	if err != nil {
		t.Fatalf("read composed config.yaml: %v", err)
	}
	for _, want := range []string{"database:", "redis:", "rocketmq:"} {
		if !strings.Contains(string(config), want) {
			t.Errorf("composed config.yaml lacks %q:\n%s", want, config)
		}
	}
	dataGo, err := os.ReadFile(filepath.Join(dir, "internal", "data", "data.go"))
	if err != nil {
		t.Fatalf("read composed data.go: %v", err)
	}
	for _, want := range []string{
		"*pgxpool.Pool",
		"*redis.Client",
		"rocketmq *rocketMQProducer",
		"NewRocketMQConsumer,",
		"NewRocketMQSubscriptions,",
	} {
		if !strings.Contains(string(dataGo), want) {
			t.Errorf("composed data.go lacks %q:\n%s", want, dataGo)
		}
	}
	if out, err := runCommand(t, root, "go", "build", "./..."); err != nil {
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("go build ./... failed after composing postgres redis:\n%s", out)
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

// rocketMQConsumerRuntimeTest is injected into the installed data package and
// run with `go test`: it swaps the package push-consumer factory seam so the
// generated consumer lifecycle and routing run without a broker.
const rocketMQConsumerRuntimeTest = `package data

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	rmq "github.com/apache/rocketmq-clients/golang/v5"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/example/fixture/app/service/demo/internal/conf"
)

func rocketMQTestData() *conf.Data {
	return &conf.Data{Rocketmq: &conf.RocketMQ{
		Endpoint:     "127.0.0.1:8081",
		AccessKey:    "ak",
		AccessSecret: "sk",
		Namespace:    "ns",
	}}
}

func rocketMQTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type fakeRocketMQPushConsumer struct {
	startErr error
	stopErr  error
	starts   int
	stops    int
}

func (f *fakeRocketMQPushConsumer) Start() error {
	f.starts++
	return f.startErr
}

func (f *fakeRocketMQPushConsumer) GracefulStop() error {
	f.stops++
	return f.stopErr
}

type rocketMQFactoryRecorder struct {
	cfgs        []*rmq.Config
	subs        [][]RocketMQSubscription
	consumes    []func(string, []byte) rmq.ConsumerResult
	consumers   []*fakeRocketMQPushConsumer
	createErrAt int
	startErrAt  int
	stopErrAt   int
}

func newRocketMQFactoryRecorder() *rocketMQFactoryRecorder {
	return &rocketMQFactoryRecorder{createErrAt: -1, startErrAt: -1, stopErrAt: -1}
}

func installRocketMQFactory(t *testing.T, rec *rocketMQFactoryRecorder) {
	t.Helper()
	orig := newRocketMQPushConsumer
	t.Cleanup(func() { newRocketMQPushConsumer = orig })
	newRocketMQPushConsumer = func(cfg *rmq.Config, subs []RocketMQSubscription, consume func(string, []byte) rmq.ConsumerResult) (rocketMQPushConsumer, error) {
		idx := len(rec.consumers)
		rec.cfgs = append(rec.cfgs, cfg)
		rec.subs = append(rec.subs, subs)
		rec.consumes = append(rec.consumes, consume)
		if rec.createErrAt == idx {
			return nil, errors.New("create boom")
		}
		consumer := &fakeRocketMQPushConsumer{}
		if rec.startErrAt == idx {
			consumer.startErr = errors.New("start boom")
		}
		if rec.stopErrAt == idx {
			consumer.stopErr = errors.New("stop boom")
		}
		rec.consumers = append(rec.consumers, consumer)
		return consumer, nil
	}
}

func TestRocketMQSubscriptionValidation(t *testing.T) {
	handler := func(context.Context, *Envelope) error { return nil }
	cases := []struct {
		name string
		subs []RocketMQSubscription
	}{
		{"empty group", []RocketMQSubscription{{Group: "", Topic: "t", Tag: "*", Handler: handler}}},
		{"blank topic", []RocketMQSubscription{{Group: "g", Topic: "  ", Tag: "*", Handler: handler}}},
		{"empty tag", []RocketMQSubscription{{Group: "g", Topic: "t", Tag: "", Handler: handler}}},
		{"nil handler", []RocketMQSubscription{{Group: "g", Topic: "t", Tag: "*"}}},
		{"duplicate group topic", []RocketMQSubscription{
			{Group: "g", Topic: "t", Tag: "a", Handler: handler},
			{Group: "g", Topic: "t", Tag: "b", Handler: handler},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewRocketMQConsumer(rocketMQTestData(), rocketMQTestLogger(), tc.subs); err == nil {
				t.Fatalf("NewRocketMQConsumer accepted %s", tc.name)
			}
		})
	}
	// The same topic in another group is allowed.
	if _, err := NewRocketMQConsumer(rocketMQTestData(), rocketMQTestLogger(), []RocketMQSubscription{
		{Group: "g1", Topic: "t", Tag: "a", Handler: handler},
		{Group: "g2", Topic: "t", Tag: "a", Handler: handler},
	}); err != nil {
		t.Fatalf("same topic across groups rejected: %v", err)
	}
}

func TestRocketMQConsumerStartsGroupsAndRoutes(t *testing.T) {
	rec := newRocketMQFactoryRecorder()
	installRocketMQFactory(t, rec)
	var gotEnv *Envelope
	var gotCtx context.Context
	fail := false
	subs := []RocketMQSubscription{
		{Group: "g1", Topic: "topic-a", Tag: "tagA", Handler: func(ctx context.Context, env *Envelope) error {
			gotCtx = ctx
			gotEnv = env
			if fail {
				return errors.New("handler boom")
			}
			return nil
		}},
		{Group: "g1", Topic: "topic-c", Tag: "*", Handler: func(context.Context, *Envelope) error { return nil }},
		{Group: "g2", Topic: "topic-b", Tag: "tagB", Handler: func(context.Context, *Envelope) error { return nil }},
	}
	consumer, err := NewRocketMQConsumer(rocketMQTestData(), rocketMQTestLogger(), subs)
	if err != nil {
		t.Fatalf("NewRocketMQConsumer: %v", err)
	}
	if err := consumer.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if len(rec.consumers) != 2 {
		t.Fatalf("push consumers = %d, want 2 groups", len(rec.consumers))
	}
	if rec.cfgs[0].ConsumerGroup != "g1" || rec.cfgs[1].ConsumerGroup != "g2" {
		t.Fatalf("consumer groups = %q, %q, want sorted g1, g2", rec.cfgs[0].ConsumerGroup, rec.cfgs[1].ConsumerGroup)
	}
	for _, cfg := range rec.cfgs {
		if cfg.Endpoint != "127.0.0.1:8081" || cfg.NameSpace != "ns" {
			t.Errorf("cfg endpoint/namespace = %q/%q", cfg.Endpoint, cfg.NameSpace)
		}
		if cfg.Credentials == nil || cfg.Credentials.AccessKey != "ak" || cfg.Credentials.AccessSecret != "sk" {
			t.Errorf("cfg credentials = %+v", cfg.Credentials)
		}
	}
	if len(rec.subs[0]) != 2 || len(rec.subs[1]) != 1 {
		t.Fatalf("subscriptions per group = %d, %d, want 2, 1", len(rec.subs[0]), len(rec.subs[1]))
	}

	env := &Envelope{ID: "evt-1", Type: "order.created", Version: "v1", ContentType: "application/json", Payload: []byte("{}")}
	body, err := env.Marshal()
	if err != nil {
		t.Fatalf("Marshal envelope: %v", err)
	}
	if res := rec.consumes[0]("topic-a", body); res.Type != rmq.ConsumerResultTypeSuccess {
		t.Fatalf("handler nil result = %v, want SUCCESS", res.Type)
	}
	if gotEnv == nil || gotEnv.ID != "evt-1" || gotEnv.Type != "order.created" {
		t.Fatalf("handler envelope = %+v", gotEnv)
	}
	if gotCtx == nil || gotCtx.Err() != nil {
		t.Fatalf("handler context = %v, want active start context", gotCtx)
	}
	fail = true
	if res := rec.consumes[0]("topic-a", body); res.Type != rmq.ConsumerResultTypeFailure {
		t.Fatalf("handler error result = %v, want FAILURE", res.Type)
	}
	fail = false
	if res := rec.consumes[0]("unknown-topic", body); res.Type != rmq.ConsumerResultTypeFailure {
		t.Fatalf("unknown topic result = %v, want FAILURE", res.Type)
	}
	if res := rec.consumes[0]("topic-a", []byte("not json")); res.Type != rmq.ConsumerResultTypeFailure {
		t.Fatalf("bad envelope result = %v, want FAILURE", res.Type)
	}
	if res := rec.consumes[1]("topic-b", body); res.Type != rmq.ConsumerResultTypeSuccess {
		t.Fatalf("second group routing result = %v, want SUCCESS", res.Type)
	}

	if err := consumer.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if gotCtx.Err() != context.Canceled {
		t.Fatalf("handler context error after Stop = %v, want context.Canceled", gotCtx.Err())
	}
	for i, consumer := range rec.consumers {
		if consumer.stops != 1 {
			t.Errorf("consumer %d stops = %d, want 1", i, consumer.stops)
		}
	}
	// A second Stop is a no-op.
	if err := consumer.Stop(context.Background()); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
	for i, consumer := range rec.consumers {
		if consumer.stops != 1 {
			t.Errorf("consumer %d stops after second Stop = %d, want 1", i, consumer.stops)
		}
	}
}

func TestRocketMQConsumerStartFailureCleansUp(t *testing.T) {
	t.Run("start error", func(t *testing.T) {
		rec := newRocketMQFactoryRecorder()
		rec.startErrAt = 1
		installRocketMQFactory(t, rec)
		var gotCtx context.Context
		subs := []RocketMQSubscription{
			{Group: "g1", Topic: "topic-a", Tag: "*", Handler: func(ctx context.Context, _ *Envelope) error {
				gotCtx = ctx
				return nil
			}},
			{Group: "g2", Topic: "topic-b", Tag: "*", Handler: func(context.Context, *Envelope) error { return nil }},
		}
		consumer, err := NewRocketMQConsumer(rocketMQTestData(), rocketMQTestLogger(), subs)
		if err != nil {
			t.Fatalf("NewRocketMQConsumer: %v", err)
		}
		if err := consumer.Start(context.Background()); err == nil || !strings.Contains(err.Error(), "g2") {
			t.Fatalf("Start error = %v, want failure naming g2", err)
		}
		if len(rec.consumers) != 2 {
			t.Fatalf("push consumers = %d, want 2", len(rec.consumers))
		}
		if rec.consumers[0].stops != 1 {
			t.Errorf("already started consumer stops = %d, want 1", rec.consumers[0].stops)
		}
		if rec.consumers[1].stops != 0 {
			t.Errorf("failed consumer starts=%d stops=%d, want stops 0", rec.consumers[1].starts, rec.consumers[1].stops)
		}
		body, _ := (&Envelope{ID: "evt"}).Marshal()
		rec.consumes[0]("topic-a", body)
		if gotCtx == nil || gotCtx.Err() != context.Canceled {
			t.Fatalf("handler context after failed Start = %v, want context.Canceled", gotCtx)
		}
	})

	t.Run("factory error", func(t *testing.T) {
		rec := newRocketMQFactoryRecorder()
		rec.createErrAt = 1
		installRocketMQFactory(t, rec)
		subs := []RocketMQSubscription{
			{Group: "g1", Topic: "topic-a", Tag: "*", Handler: func(context.Context, *Envelope) error { return nil }},
			{Group: "g2", Topic: "topic-b", Tag: "*", Handler: func(context.Context, *Envelope) error { return nil }},
		}
		consumer, err := NewRocketMQConsumer(rocketMQTestData(), rocketMQTestLogger(), subs)
		if err != nil {
			t.Fatalf("NewRocketMQConsumer: %v", err)
		}
		if err := consumer.Start(context.Background()); err == nil || !strings.Contains(err.Error(), "g2") {
			t.Fatalf("Start error = %v, want failure naming g2", err)
		}
		if len(rec.consumers) != 1 || rec.consumers[0].stops != 1 {
			t.Fatalf("started consumer cleanup = %+v", rec.consumers)
		}
	})
}

func TestRocketMQConsumerEmptySubscriptionsNoop(t *testing.T) {
	rec := newRocketMQFactoryRecorder()
	installRocketMQFactory(t, rec)
	consumer, err := NewRocketMQConsumer(rocketMQTestData(), rocketMQTestLogger(), nil)
	if err != nil {
		t.Fatalf("NewRocketMQConsumer: %v", err)
	}
	if err := consumer.Start(context.Background()); err != nil {
		t.Fatalf("Start with no subscriptions: %v", err)
	}
	if err := consumer.Stop(context.Background()); err != nil {
		t.Fatalf("Stop with no subscriptions: %v", err)
	}
	if len(rec.cfgs) != 0 {
		t.Fatalf("empty subscriptions created push consumers: %d", len(rec.cfgs))
	}

	// The producer remains available and lazy when the app consumes nothing.
	data, cleanup, err := NewData(rocketMQTestData())
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()
	if data.rocketmq == nil {
		t.Fatal("Data.rocketmq is nil")
	}
	if err := data.rocketmq.Publish(context.Background(), "topic", "", "", nil); err == nil {
		t.Fatal("Publish(nil envelope) succeeded, want envelope validation error without connecting")
	}
}

func TestRocketMQConsumerStopReturnsStopErrors(t *testing.T) {
	rec := newRocketMQFactoryRecorder()
	rec.stopErrAt = 0
	installRocketMQFactory(t, rec)
	consumer, err := NewRocketMQConsumer(rocketMQTestData(), rocketMQTestLogger(), []RocketMQSubscription{
		{Group: "g1", Topic: "topic-a", Tag: "*", Handler: func(context.Context, *Envelope) error { return nil }},
	})
	if err != nil {
		t.Fatalf("NewRocketMQConsumer: %v", err)
	}
	if err := consumer.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := consumer.Stop(context.Background()); err == nil || !strings.Contains(err.Error(), "stop boom") {
		t.Fatalf("Stop error = %v, want stop boom", err)
	}
}

func isUUIDv4(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, r := range id {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		case 14:
			if r != '4' {
				return false
			}
		case 19:
			if r != '8' && r != '9' && r != 'a' && r != 'b' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdef", r) {
				return false
			}
		}
	}
	return true
}

func TestRocketMQEnvelope(t *testing.T) {
	payload := &conf.ServerGRPC{Network: "tcp", Address: "0.0.0.0:9000", Timeout: "1s"}
	before := time.Now().UTC()
	env, err := NewEnvelope("order.created", payload)
	if err != nil {
		t.Fatalf("NewEnvelope: %v", err)
	}
	after := time.Now().UTC()
	if env.Type != "order.created" || env.Version != "v1" || env.ContentType != "application/protobuf" {
		t.Fatalf("envelope metadata = type %q version %q content_type %q", env.Type, env.Version, env.ContentType)
	}
	if !isUUIDv4(env.ID) {
		t.Fatalf("envelope id = %q, want UUID v4", env.ID)
	}
	if env.OccurredAt.Location() != time.UTC || env.OccurredAt.Before(before) || env.OccurredAt.After(after) {
		t.Fatalf("occurred_at = %v, want current UTC between %v and %v", env.OccurredAt, before, after)
	}
	if len(env.Payload) == 0 {
		t.Fatal("envelope payload is empty")
	}

	body, err := env.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("unmarshal envelope JSON: %v", err)
	}
	encoded, ok := raw["payload"].(string)
	if !ok {
		t.Fatalf("JSON payload type = %T, want base64 string", raw["payload"])
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || !bytes.Equal(decoded, env.Payload) {
		t.Fatalf("JSON payload base64 mismatch: decoded %v err %v want %v", decoded, err, env.Payload)
	}
	var protobufRoundTrip Envelope
	if err := json.Unmarshal(body, &protobufRoundTrip); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	var got conf.ServerGRPC
	if err := protobufRoundTrip.UnmarshalTo(&got); err != nil {
		t.Fatalf("UnmarshalTo protobuf: %v", err)
	}
	if got.Network != payload.Network || got.Address != payload.Address || got.Timeout != payload.Timeout {
		t.Fatalf("protobuf payload round trip = %+v, want %+v", got, payload)
	}

	jsonBody, err := protojson.Marshal(payload)
	if err != nil {
		t.Fatalf("protojson.Marshal: %v", err)
	}
	jsonEnv := &Envelope{
		ID:          "evt-json",
		Type:        "order.created",
		Version:     "v1",
		OccurredAt:  time.Now().UTC(),
		ContentType: "application/json",
		Payload:     jsonBody,
	}
	jsonMessage, err := jsonEnv.Marshal()
	if err != nil {
		t.Fatalf("Marshal json envelope: %v", err)
	}
	raw = nil
	if err := json.Unmarshal(jsonMessage, &raw); err != nil {
		t.Fatalf("unmarshal json envelope JSON: %v", err)
	}
	encodedJSON, ok := raw["payload"].(string)
	if !ok {
		t.Fatalf("application/json payload in JSON envelope has type %T, want base64 string", raw["payload"])
	}
	decodedJSON, err := base64.StdEncoding.DecodeString(encodedJSON)
	if err != nil || !bytes.Equal(decodedJSON, jsonBody) {
		t.Fatalf("application/json payload base64 mismatch: decoded %v err %v want %v", decodedJSON, err, jsonBody)
	}
	var jsonRoundTrip Envelope
	if err := json.Unmarshal(jsonMessage, &jsonRoundTrip); err != nil {
		t.Fatalf("unmarshal json envelope: %v", err)
	}
	var gotJSON conf.ServerGRPC
	if err := jsonRoundTrip.UnmarshalTo(&gotJSON); err != nil {
		t.Fatalf("UnmarshalTo application/json: %v", err)
	}
	if gotJSON.Network != payload.Network || gotJSON.Address != payload.Address || gotJSON.Timeout != payload.Timeout {
		t.Fatalf("application/json payload round trip = %+v, want %+v", gotJSON, payload)
	}

	unknown := &Envelope{ContentType: "text/plain", Payload: jsonBody}
	if err := unknown.UnmarshalTo(&gotJSON); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("unknown content type error = %v, want unsupported error", err)
	}
}

func TestRocketMQProducerUnreachableEndpoint(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve unreachable endpoint: %v", err)
	}
	endpoint := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close reserved listener: %v", err)
	}

	origNewProducer := rmq.NewProducer
	t.Cleanup(func() { rmq.NewProducer = origNewProducer })
	constructs := 0
	rmq.NewProducer = func(cfg *rmq.Config, opts ...rmq.ProducerOption) (rmq.Producer, error) {
		constructs++
		return origNewProducer(cfg, opts...)
	}

	producer := newRocketMQProducer(&conf.RocketMQ{
		Endpoint:     endpoint,
		AccessKey:    "ak",
		AccessSecret: "sk",
	})
	if producer.started || producer.client != nil {
		t.Fatalf("new producer eagerly initialized a client: started=%v client=%v", producer.started, producer.client)
	}
	if err := producer.Close(); err != nil {
		t.Fatalf("Close before start: %v", err)
	}
	if producer.started || producer.client != nil {
		t.Fatal("Close before start mutated the producer")
	}

	env, err := NewEnvelope("order.created", &conf.ServerGRPC{Address: "0.0.0.0:9000"})
	if err != nil {
		t.Fatalf("NewEnvelope: %v", err)
	}
	publish := func(t *testing.T) {
		t.Helper()
		start := time.Now()
		done := make(chan error, 1)
		go func() {
			done <- producer.Publish(context.Background(), "orders", "created", "key-1", env)
		}()
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("Publish against an unreachable endpoint succeeded")
			}
			if elapsed := time.Since(start); elapsed > 10*time.Second {
				t.Fatalf("Publish took %s against an unreachable endpoint, want a prompt failure", elapsed)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("Publish hung against an unreachable endpoint")
		}
	}

	publish(t)
	publish(t)
	if constructs != 2 {
		t.Fatalf("producer client constructions = %d, want 2 (first Publish and retry)", constructs)
	}
	if producer.started || producer.client != nil {
		t.Fatalf("failed Publish left the producer started: started=%v client=%v", producer.started, producer.client)
	}
	if err := producer.Close(); err != nil {
		t.Fatalf("Close after failed Publish: %v", err)
	}
}
`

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

// TestComponentAddRocketMQAdminBuilds installs rocketmq into a generated admin
// app with the production runner and proves the admin-relative proto import,
// app lifecycle seams and v5 client module build exactly like service.
func TestComponentAddRocketMQAdminBuilds(t *testing.T) {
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
		"component", "add", "demo", "rocketmq")
	if code != 0 {
		if looksLikeMissingDependencies(stderr) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(stderr))
		}
		t.Fatalf("component add exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	dir := filepath.Join(root, "app", "admin", "demo")
	for _, rel := range []string{
		"internal/data/rocketmq.go",
		"internal/data/rocketmq_handlers.go",
		"internal/conf/conf_rocketmq.proto",
		"internal/conf/conf_rocketmq.pb.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s after admin install: %v", rel, err)
		}
	}
	shared, err := os.ReadFile(filepath.Join(dir, "internal", "conf", "conf.proto"))
	if err != nil {
		t.Fatalf("read conf.proto: %v", err)
	}
	for _, want := range []string{
		`import "admin/demo/internal/conf/conf_rocketmq.proto";`,
		"Data data = 2 [(buf.validate.field).required = true];",
		"RocketMQ rocketmq = 3 [(buf.validate.field).required = true];",
	} {
		if !strings.Contains(string(shared), want) {
			t.Errorf("conf.proto lacks %q after admin install:\n%s", want, shared)
		}
	}
	mainGo, err := os.ReadFile(filepath.Join(dir, "cmd", "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	for _, want := range []string{
		"// kratos-kit:app-params\n\trocketmqConsumer *data.RocketMQConsumer,",
		"// kratos-kit:app-servers\n\t\t\trocketmqConsumer,",
	} {
		if !strings.Contains(string(mainGo), want) {
			t.Errorf("main.go lacks %q after admin install:\n%s", want, mainGo)
		}
	}
	wireGen, err := os.ReadFile(filepath.Join(dir, "cmd", "wire_gen.go"))
	if err != nil {
		t.Fatalf("read wire_gen.go: %v", err)
	}
	for _, want := range []string{
		"data.NewRocketMQConsumer(",
		"data.NewRocketMQSubscriptions()",
	} {
		if !strings.Contains(string(wireGen), want) {
			t.Errorf("wire_gen.go lacks %q after admin install:\n%s", want, wireGen)
		}
	}
	if out, err := runCommand(t, root, "go", "build", "./..."); err != nil {
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("go build ./... failed after admin install:\n%s", out)
	}
}
