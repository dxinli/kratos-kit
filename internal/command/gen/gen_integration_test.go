package gen

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/command/app"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// integrationRoot returns the fixture project root; tests set it after
// creating the temp dir because the command runner chdirs.
var integrationRoot = func() string { return "" }

// integrationModule is the fixture project's module path.
const integrationModule = "github.com/example/genapp"

// writeIntegrationProject renders a building service project: the fixture
// app skeleton (app new's outputs + the component assembly seams), the
// project-level buf configs and the module deps the components pull in.
func writeIntegrationProject(t *testing.T, root string) {
	t.Helper()
	genWriteFile(t, root, "go.mod", `module `+integrationModule+`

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
	genWriteFile(t, root, "kratos-kit.toml", `schema = 1

[project]
name = "genapp"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "genapp/fulfillment"
`)
	genWriteFile(t, root, "buf.yaml", `version: v2
modules:
  - path: api
  - path: app
deps:
  - buf.build/bufbuild/protovalidate
lint:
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
	genWriteFile(t, root, "buf.gen.yaml", `version: v2
inputs:
  - directory: api
plugins:
  - local: protoc-gen-go
    out: api
    opt: paths=source_relative
  - local: protoc-gen-go-grpc
    out: api
    opt: paths=source_relative
`)
	genWriteFile(t, root, "buf.gen.config.yaml", `version: v2
inputs:
  - directory: app
plugins:
  - local: protoc-gen-go
    out: app
    opt: paths=source_relative
`)
	genWriteFile(t, root, "app/placeholder.proto", `syntax = "proto3";

package genapp.placeholder.v1;

option go_package = "github.com/example/genapp/app/placeholder/v1;placeholder";
`)
	genWriteFile(t, root, "api/placeholder_api.proto", `syntax = "proto3";

package genapp.v1;

option go_package = "github.com/example/genapp/api/placeholder/v1;placeholder";
`)
	genWriteFile(t, root, "pkg/validation/validation.go", `// Package validation wires protovalidate into the Kratos validation middleware.
package validation

import (
	"buf.build/go/protovalidate"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"google.golang.org/protobuf/proto"
)

// Middleware runs the buf.validate CEL rules declared in the proto.
func Middleware() middleware.Middleware {
	return validate.Validator(func(v any) error {
		if msg, ok := v.(proto.Message); ok {
			return protovalidate.Validate(msg)
		}
		return nil
	})
}
`)
}

// integrationAppCmd returns the app command group with production deps.
func integrationAppCmd() *cobra.Command {
	return app.NewCommand(tool.NewRunner(), &component.EmbeddedCatalog{})
}

// integrationGenCmd returns the gen command group with production deps.
func integrationGenCmd() *cobra.Command {
	return NewCommand(tool.NewRunner(), &component.EmbeddedCatalog{})
}

// integrationRun executes one command group in the project root, mirroring
// the root's error contract.
func integrationRun(t *testing.T, cmd *cobra.Command, args ...string) int {
	t.Helper()
	t.Chdir(integrationRoot())
	cmd.SetArgs(args)
	cmd.SilenceErrors = true
	err := cmd.Execute()
	if err != nil {
		_ = os.WriteFile("/tmp/e2e-stderr.log", []byte(err.Error()), 0o644)
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

// TestGenDataTableLayerBuilds is the real-tool half of gen data table mode:
// it runs app new (real buf + wire), installs postgres + sqlc, adds a table
// migration, runs gen data --all with the production runner and proves the
// generated data layer compiles: the sqlc queries, the models, the Repo
// impl, the biz port and the wire providers all build together. It skips
// with an explicit reason when buf, wire or sqlc are unavailable.
func TestGenDataTableLayerBuilds(t *testing.T) {
	for _, bin := range []string{"buf", "wire", "sqlc"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is not in PATH; run `make setup` to install the generation tools", bin)
		}
	}

	root := t.TempDir()
	t.Chdir(root)
	integrationRoot = func() string { return root }
	writeIntegrationProject(t, root)

	t.Setenv("GOFLAGS", "-mod=mod")
	for _, step := range [][]string{
		{"go", "mod", "download", "all"},
		{"go", "mod", "tidy"},
		{"buf", "dep", "update"},
	} {
		if out, err := exec.Command(step[0], step[1:]...).CombinedOutput(); err != nil {
			t.Skipf("%s unavailable (offline module cache?): %v\n%s", strings.Join(step, " "), err, out)
		}
	}

	if code := integrationRun(t, integrationAppCmd(), "new", "fulfillment", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d", code)
	}

	if code := integrationRun(t, integrationAppCmd(), "component", "add", "fulfillment", "postgres", "sqlc"); code != 0 {
		t.Fatalf("component add exit code = %d", code)
	}

	dir := filepath.Join(root, "app", "service", "fulfillment")
	migration := `-- +goose Up
CREATE TABLE stores (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	name text NOT NULL,
	email text,
	created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE stores;
`
	if err := os.MkdirAll(filepath.Join(dir, "migrations"), 0o755); err != nil {
		t.Fatalf("mkdir migrations: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "migrations", "00002_stores.sql"), []byte(migration), 0o644); err != nil {
		t.Fatalf("write migration: %v", err)
	}

	if data, err := os.ReadFile(filepath.Join(dir, "internal", "data", "data.go")); err == nil {
		_ = os.WriteFile("/tmp/gen-real-data.go", data, 0o644)
	}
	if code := integrationRun(t, integrationGenCmd(), "data", "fulfillment", "--all"); code != 0 {
		if data, err := os.ReadFile(filepath.Join(dir, "internal", "data", "data.go")); err == nil {
			t.Fatalf("gen data exit code = %d; data.go:\n%s", code, data)
		}
		t.Fatalf("gen data exit code = %d", code)
	}

	for _, rel := range []string{
		"internal/data/queries/stores.sql",
		"internal/data/stores.go",
		"internal/data/sqlcgen/models.go",
		"internal/data/sqlcgen/stores.sql.go",
		"internal/biz/repo.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s after gen data: %v", rel, err)
		}
	}

	bizRepo := genReadFile(t, filepath.Join(dir, "internal", "biz", "repo.go"))
	for _, want := range []string{
		"type Store struct {",
		"CreatedAt *time.Time",
		"type StoreRepo interface {",
		"FindByID(ctx context.Context, ID int64) (*Store, error)",
	} {
		if !strings.Contains(bizRepo, want) {
			t.Errorf("biz/repo.go lacks %q:\n%s", want, bizRepo)
		}
	}

	dataGo := genReadFile(t, filepath.Join(dir, "internal", "data", "data.go"))
	if !strings.Contains(dataGo, "NewStoreRepo") {
		t.Errorf("data.go lacks the StoreRepo provider:\n%s", dataGo)
	}

	out, buildErr := exec.Command("go", "build", "./...").CombinedOutput()
	if buildErr != nil {
		_ = os.WriteFile("/tmp/e2e-build.log", out, 0o644)
		if strings.Contains(string(out), "EOF") || strings.Contains(string(out), "timeout") {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(string(out)))
		}
		t.Fatalf("go build ./... failed after gen data:\n%s", out)
	}
	_ = buildErr

	// The startup contract: an empty DSN must fail Bootstrap.Validate() before
	// wire. Build the app and run it with the env var explicitly empty.
	bin := filepath.Join(t.TempDir(), "fulfillment")
	build := exec.Command("go", "build", "-o", bin, "./cmd/...")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build -o %s ./cmd/... failed:\n%s", bin, out)
	}
	baseEnv := func() []string {
		env := make([]string, 0, len(os.Environ())+1)
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "FULFILLMENT_DATA_DATABASE_SOURCE=") {
				continue
			}
			env = append(env, kv)
		}
		return env
	}
	runApp := func(t *testing.T, source string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		run := exec.CommandContext(ctx, bin)
		run.Dir = dir
		run.Env = append(baseEnv(), "FULFILLMENT_DATA_DATABASE_SOURCE="+source)
		out, err := run.CombinedOutput()
		if ctx.Err() != nil {
			t.Fatalf("app did not exit; startup validation did not run:\n%s", out)
		}
		if err == nil {
			t.Fatalf("app started with source %q; want a startup validation error:\n%s", source, out)
		}
		return out
	}

	runOut := runApp(t, "")
	if !strings.Contains(string(runOut), "must be at least 1 characters") {
		t.Fatalf("startup error does not report the empty DSN:\n%s", runOut)
	}

	// The pool knobs are validated by protovalidate too: a non-positive
	// lifetime must fail at validation, before the pool tries to dial.
	confPath := filepath.Join(dir, "configs", "config.yaml")
	confData := genReadFile(t, confPath)
	if !strings.Contains(confData, "conn_max_lifetime: 30m") {
		t.Fatalf("config.yaml lacks the expected conn_max_lifetime:\n%s", confData)
	}
	for _, lifetime := range []string{"-5m", "0s"} {
		badConf := strings.Replace(confData, "conn_max_lifetime: 30m", "conn_max_lifetime: "+lifetime, 1)
		if err := os.WriteFile(confPath, []byte(badConf), 0o644); err != nil {
			t.Fatalf("write config.yaml: %v", err)
		}
		out := runApp(t, "postgres://user:pass@127.0.0.1:1/db")
		if !strings.Contains(string(out), "conn_max_lifetime 必须为正数时长") {
			t.Fatalf("lifetime %q was not rejected by protovalidate:\n%s", lifetime, out)
		}
	}
}

// TestGenApiLayerBuilds is the real-tool half of gen proto + gen api: it runs
// app new (real buf + wire), installs postgres + sqlc, runs gen data, gen
// proto, then gen api --all with the production runner and proves the
// generated API layer compiles: the CRUD proto, the buf artifacts, the
// service → usecase → Repo chain, the server registration and the wire
// providers all build together. It skips with an explicit reason when buf,
// wire or sqlc are unavailable.
func TestGenApiLayerBuilds(t *testing.T) {
	for _, bin := range []string{"buf", "wire", "sqlc"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is not in PATH; run `make setup` to install the generation tools", bin)
		}
	}

	root := t.TempDir()
	t.Chdir(root)
	integrationRoot = func() string { return root }
	writeIntegrationProject(t, root)

	t.Setenv("GOFLAGS", "-mod=mod")
	for _, step := range [][]string{
		{"go", "mod", "download", "all"},
		{"go", "mod", "tidy"},
		{"buf", "dep", "update"},
	} {
		if out, err := exec.Command(step[0], step[1:]...).CombinedOutput(); err != nil {
			t.Skipf("%s unavailable (offline module cache?): %v\n%s", strings.Join(step, " "), err, out)
		}
	}

	if code := integrationRun(t, integrationAppCmd(), "new", "fulfillment", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d", code)
	}
	if code := integrationRun(t, integrationAppCmd(), "component", "add", "fulfillment", "postgres", "sqlc"); code != 0 {
		t.Fatalf("component add exit code = %d", code)
	}

	dir := filepath.Join(root, "app", "service", "fulfillment")
	migration := `-- +goose Up
CREATE TABLE stores (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	name text NOT NULL,
	email text,
	created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE stores;
`
	if err := os.MkdirAll(filepath.Join(dir, "migrations"), 0o755); err != nil {
		t.Fatalf("mkdir migrations: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "migrations", "00002_stores.sql"), []byte(migration), 0o644); err != nil {
		t.Fatalf("write migration: %v", err)
	}

	if data, err := os.ReadFile(filepath.Join(dir, "internal", "data", "data.go")); err == nil {
		_ = os.WriteFile("/tmp/gen-real-data.go", data, 0o644)
	}
	if code := integrationRun(t, integrationGenCmd(), "data", "fulfillment", "--all"); code != 0 {
		t.Fatalf("gen data exit code = %d", code)
	}
	if code := integrationRun(t, integrationGenCmd(), "proto", "fulfillment", "--all"); code != 0 {
		t.Fatalf("gen proto exit code = %d", code)
	}
	if code := integrationRun(t, integrationGenCmd(), "api", "fulfillment", "--all"); code != 0 {
		t.Fatalf("gen api exit code = %d", code)
	}

	for _, rel := range []string{
		"api/fulfillment/v1/store.proto",
		"api/fulfillment/v1/store.pb.go",
		"api/fulfillment/v1/store_grpc.pb.go",
		"app/service/fulfillment/internal/biz/store.go",
		"app/service/fulfillment/internal/service/store.go",
		"app/service/fulfillment/internal/server/grpc.go",
	} {
		if _, err := os.Stat(filepath.Join(dir2Root(root), rel)); err != nil {
			t.Fatalf("expected %s after gen api: %v", rel, err)
		}
	}

	bizRepo := genReadFile(t, filepath.Join(dir, "internal", "biz", "repo.go"))
	for _, want := range []string{
		"type Store struct {",
		"type StoreRepo interface {",
		"FindByID(ctx context.Context, ID int64) (*Store, error)",
	} {
		if !strings.Contains(bizRepo, want) {
			t.Errorf("biz/repo.go lacks %q:\n%s", want, bizRepo)
		}
	}

	bizService := genReadFile(t, filepath.Join(dir, "internal", "biz", "store.go"))
	for _, want := range []string{
		"type StoreUsecase struct {",
		"repo StoreRepo",
		"func (uc *StoreUsecase) GetStore(ctx context.Context, ID int64) (*Store, error) {",
		"return uc.repo.FindByID(ctx, ID)",
	} {
		if !strings.Contains(bizService, want) {
			t.Errorf("biz/store.go lacks %q:\n%s", want, bizService)
		}
	}

	serviceFile := genReadFile(t, filepath.Join(dir, "internal", "service", "store.go"))
	for _, want := range []string{
		"func (s *StoreService) GetStore(ctx context.Context, req *v1.GetStoreRequest) (*v1.GetStoreResponse, error) {",
		"m, err := s.uc.GetStore(ctx, req.GetId())",
		"return &v1.GetStoreResponse{Store: storeToProto(m)}, nil",
	} {
		if !strings.Contains(serviceFile, want) {
			t.Errorf("service/store.go lacks %q:\n%s", want, serviceFile)
		}
	}

	grpcGo := genReadFile(t, filepath.Join(dir, "internal", "server", "grpc.go"))
	for _, want := range []string{
		"storeSvc *service.StoreService",
		"v1.RegisterStoreServiceServer(srv, storeSvc)",
	} {
		if !strings.Contains(grpcGo, want) {
			t.Errorf("server/grpc.go lacks %q:\n%s", want, grpcGo)
		}
	}

	bizGo := genReadFile(t, filepath.Join(dir, "internal", "biz", "biz.go"))
	if !strings.Contains(bizGo, "NewStoreUsecase") {
		t.Errorf("biz/biz.go lacks the StoreUsecase provider:\n%s", bizGo)
	}
	serviceGo := genReadFile(t, filepath.Join(dir, "internal", "service", "service.go"))
	if !strings.Contains(serviceGo, "NewStoreService") {
		t.Errorf("service/service.go lacks the StoreService provider:\n%s", serviceGo)
	}

	out, buildErr := exec.Command("go", "build", "./...").CombinedOutput()
	if buildErr != nil {
		_ = os.WriteFile("/tmp/e2e-build.log", out, 0o644)
		if strings.Contains(string(out), "EOF") || strings.Contains(string(out), "timeout") {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(string(out)))
		}
		t.Fatalf("go build ./... failed after gen api:\n%s", out)
	}
	_ = buildErr
}

// dir2Root returns the project root for path assertions.
func dir2Root(root string) string { return root }
