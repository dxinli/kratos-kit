package tool

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestExecRunnerInvokesProjectTools proves the production runner shells out to
// the project's buf and wire in the documented order, observable through a
// tool log without installing the real tools. Preflight runs before any
// generation step; buf generates the conf and API packages from the
// project-level templates; wire regenerates the app wiring.
func TestExecRunnerInvokesProjectTools(t *testing.T) {
	root := t.TempDir()
	appDir := filepath.Join(root, "app", "service", "demo")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatalf("create app dir: %v", err)
	}
	writeFile(t, root, "go.mod", "module example.com/fixture\n\ngo 1.27.4\n")
	bin, log := fakeTools(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_TOOL_LOG", log)

	req := Request{
		ProjectRoot: root,
		AppDir:      "app/service/demo",
		ConfPath:    "app/service/demo/internal/conf",
		APIPath:     "api/demo/v1",
	}
	runner := NewRunner()
	if err := runner.Preflight(req); err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if err := runner.GenerateConf(req); err != nil {
		t.Fatalf("generate conf: %v", err)
	}
	if err := runner.GenerateAPI(req); err != nil {
		t.Fatalf("generate api: %v", err)
	}
	if err := runner.GenerateWire(req); err != nil {
		t.Fatalf("generate wire: %v", err)
	}

	want := []string{
		"buf|" + root + "|generate --template buf.gen.config.yaml --path app/service/demo/internal/conf",
		"buf|" + root + "|generate --template buf.gen.yaml --path api/demo/v1",
		"wire|" + appDir + "|./cmd",
	}
	if got := toolCalls(t, log); !reflect.DeepEqual(got, want) {
		t.Errorf("tool calls = %v, want %v", got, want)
	}
}

func TestExecRunnerPrefersGoToolWire(t *testing.T) {
	root := t.TempDir()
	appDir := filepath.Join(root, "app", "service", "demo")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatalf("create app dir: %v", err)
	}
	writeFile(t, root, "go.mod", `module example.com/fixture

go 1.27.4

tool github.com/google/wire/cmd/wire
`)
	bin, log := fakeTools(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_TOOL_LOG", log)

	req := Request{ProjectRoot: root, AppDir: "app/service/demo"}
	runner := NewRunner()
	if err := runner.Preflight(req); err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if err := runner.GenerateWire(req); err != nil {
		t.Fatalf("generate wire: %v", err)
	}

	want := []string{
		"go|" + root + "|tool -n wire",
		"go|" + appDir + "|tool wire ./cmd",
	}
	if got := toolCalls(t, log); !reflect.DeepEqual(got, want) {
		t.Errorf("tool calls = %v, want %v", got, want)
	}
}

// TestExecRunnerPreflightFailsWhenGoToolWireUnresolvable pins the preflight
// guarantee: an uncached or broken go.mod tool directive fails before any
// source file is written, not in GenerateWire.
func TestExecRunnerPreflightFailsWhenGoToolWireUnresolvable(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", `module example.com/fixture

go 1.27.4

tool github.com/google/wire/cmd/wire
`)
	bin := t.TempDir()
	const okBody = "#!/bin/sh\nexit 0\n"
	const failBody = "#!/bin/sh\necho 'go: no such tool \"wire\"' >&2\nexit 2\n"
	if err := os.WriteFile(filepath.Join(bin, "buf"), []byte(okBody), 0o755); err != nil {
		t.Fatalf("write fake buf: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(failBody), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}
	t.Setenv("PATH", bin)

	runner := NewRunner()
	err := runner.Preflight(Request{ProjectRoot: root})
	if err == nil {
		t.Fatal("preflight succeeded, want an unresolvable wire error")
	}
	if !strings.Contains(err.Error(), "go tool -n wire") {
		t.Errorf("error = %v, want it to name the failed probe", err)
	}
}

// TestExecRunnerGeneratesSchema proves the data backend step runs
// `go tool sqlc generate` inside the app directory: sqlc is declared in the
// go.mod tool directives by the sqlc component, not installed on PATH.
func TestExecRunnerGeneratesSchema(t *testing.T) {
	root := t.TempDir()
	appDir := filepath.Join(root, "app", "service", "demo")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatalf("create app dir: %v", err)
	}
	writeFile(t, root, "go.mod", `module example.com/fixture

go 1.27.4

require github.com/sqlc-dev/sqlc v1.31.1

tool github.com/sqlc-dev/sqlc/cmd/sqlc
`)
	bin, log := fakeTools(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_TOOL_LOG", log)

	req := Request{ProjectRoot: root, AppDir: "app/service/demo"}
	runner := NewRunner()
	if err := runner.GenerateSchema(req); err != nil {
		t.Fatalf("generate schema: %v", err)
	}

	want := []string{"go|" + appDir + "|tool sqlc generate"}
	if got := toolCalls(t, log); !reflect.DeepEqual(got, want) {
		t.Errorf("tool calls = %v, want %v", got, want)
	}
}

// TestExecRunnerGenerateSchemaRequiresGoModTool proves a missing sqlc tool
// directive fails with an actionable error instead of falling back to PATH.
func TestExecRunnerGenerateSchemaRequiresGoModTool(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/fixture\n\ngo 1.27.4\n")
	runner := NewRunner()
	err := runner.GenerateSchema(Request{ProjectRoot: root, AppDir: "app/service/demo"})
	if err == nil {
		t.Fatal("generate schema succeeded without a go.mod tool directive")
	}
	if !strings.Contains(err.Error(), "github.com/sqlc-dev/sqlc/cmd/sqlc") {
		t.Errorf("error = %v, want it to name the missing tool package", err)
	}
}

// TestExecRunnerTidyAndBuild proves the install-phase steps run go mod tidy
// and go build ./... at the project root, after generation, so a component
// install can compile-check its output.
func TestExecRunnerTidyAndBuild(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/fixture\n\ngo 1.27.4\n")
	bin, log := fakeTools(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_TOOL_LOG", log)

	req := Request{ProjectRoot: root, AppDir: "app/service/demo"}
	runner := NewRunner()
	if err := runner.Tidy(req); err != nil {
		t.Fatalf("tidy: %v", err)
	}
	if err := runner.Build(req); err != nil {
		t.Fatalf("build: %v", err)
	}

	want := []string{
		"go|" + root + "|mod tidy",
		"go|" + root + "|build ./...",
	}
	if got := toolCalls(t, log); !reflect.DeepEqual(got, want) {
		t.Errorf("tool calls = %v, want %v", got, want)
	}
}

// TestExecRunnerFoldsToolStderrIntoError proves a failed tool step reports
// the tool's own diagnosis, so the CLI error is actionable.
func TestExecRunnerFoldsToolStderrIntoError(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/fixture\n\ngo 1.27.4\n")
	bin := t.TempDir()
	const failBody = "#!/bin/sh\necho 'cannot find buf module' >&2\nexit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "buf"), []byte(failBody), 0o755); err != nil {
		t.Fatalf("write fake buf: %v", err)
	}
	t.Setenv("PATH", bin)

	runner := NewRunner()
	err := runner.GenerateConf(Request{ProjectRoot: root, ConfPath: "conf"})
	if err == nil {
		t.Fatal("generate conf succeeded, want the tool failure")
	}
	for _, needle := range []string{"buf generate", "cannot find buf module"} {
		if !strings.Contains(err.Error(), needle) {
			t.Errorf("error = %v, want it to contain %q", err, needle)
		}
	}
}

// fakeTools installs fake buf, wire, sqlc and go executables that append their
// invocation to a log file, so the production runner's command lines are
// observable without installing the real tools.
func fakeTools(t *testing.T) (bin, log string) {
	t.Helper()
	bin = t.TempDir()
	log = filepath.Join(t.TempDir(), "calls.log")
	const body = `#!/bin/sh
printf '%s|%s|%s\n' "$(basename "$0")" "$PWD" "$*" >> "$FAKE_TOOL_LOG"
`
	for _, name := range []string{"buf", "wire", "sqlc", "go"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatalf("write fake %s: %v", name, err)
		}
	}
	return bin, log
}

func toolCalls(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("read tool log: %v", err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}
