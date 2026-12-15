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

// TestComponentAddSqlcBuilds installs sqlc (which pulls postgres) into a
// generated service app with the production runner and proves the project
// still builds: sqlc.yaml / migrations / queries scaffolding, the mise tool
// entry and the metadata recording both components. It skips with an explicit
// reason when buf, wire or the module cache are unavailable.
func TestComponentAddSqlcBuilds(t *testing.T) {
	for _, bin := range []string{"buf", "wire", "protoc-gen-go", "protoc-gen-go-grpc"} {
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
		"component", "add", "demo", "sqlc")
	if code != 0 {
		if looksLikeMissingDependencies(stderr) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(stderr))
		}
		t.Fatalf("component add exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	dir := filepath.Join(root, "app", "service", "demo")
	for _, rel := range []string{
		"sqlc.yaml",
		"migrations/00001_init.sql",
		"internal/data/queries/dummy.sql",
		"internal/conf/conf_postgres.proto",
		"internal/data/postgres.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s after install: %v", rel, err)
		}
	}

	yaml, err := os.ReadFile(filepath.Join(dir, "sqlc.yaml"))
	if err != nil {
		t.Fatalf("read sqlc.yaml: %v", err)
	}
	for _, want := range []string{
		"version: \"2\"",
		"schema: migrations",
		"queries: internal/data/queries",
		"engine: postgresql",
		"package: sqlcgen",
		"out: internal/data/sqlcgen",
		"sql_package: pgx/v5",
	} {
		if !strings.Contains(string(yaml), want) {
			t.Errorf("sqlc.yaml lacks %q:\n%s", want, yaml)
		}
	}

	// sqlc and goose land in go.mod as module requirements + tool directives;
	// Go tools are not written as mise binary entries.
	goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, want := range []string{
		"github.com/sqlc-dev/sqlc v1.31.1",
		"github.com/pressly/goose/v3 v3.30.2",
		"github.com/sqlc-dev/sqlc/cmd/sqlc",
		"github.com/pressly/goose/v3/cmd/goose",
	} {
		if !strings.Contains(string(goMod), want) {
			t.Errorf("go.mod lacks %q:\n%s", want, goMod)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "mise.toml")); err == nil {
		t.Errorf("component add created mise.toml for Go tools")
	}

	// Metadata records sqlc as the data backend and postgres as its
	// dependency.
	metaData, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	for _, want := range []string{"name = \"sqlc\"", "name = \"postgres\""} {
		if !strings.Contains(string(metaData), want) {
			t.Errorf("metadata lacks %q:\n%s", want, metaData)
		}
	}

	if out, err := runCommand(t, root, "go", "build", "./..."); err != nil {
		if looksLikeMissingDependencies(out) {
			t.Skipf("required module dependencies unavailable: %s", strings.TrimSpace(out))
		}
		t.Fatalf("go build ./... failed after install:\n%s", out)
	}
}
