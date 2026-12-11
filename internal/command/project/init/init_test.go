package init_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	projectinit "github.com/dxinli/kratos-kit/internal/command/project/init"
)

// runInit executes project init directly, mirroring the root's error
// handling: errors become exit code 1 and a single "Error:" line on stderr.
func runInit(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	if len(args) > 0 && args[0] == "init" {
		args = args[1:]
	}
	cmd := projectinit.NewCommand()
	cmd.SetArgs(args)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors = true
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(&errOut, "Error: %v\n", err)
		code = 1
	}
	return out.String(), errOut.String(), code
}

// initProject builds the fixture an existing project init takes over: a
// go.mod plus one service and one interface app with configs and Compose
// fragments.
func initProject(t *testing.T) string {
	t.Helper()
	root := newTestProjectRoot(t, "example.com/xianke")

	writeFile(t, filepath.Join(root, "app", "service", "fulfillment", "configs", "config.yaml"),
		"server:\n  grpc:\n    address: \"127.0.0.1:9004\"\n")
	writeFile(t, filepath.Join(root, "app", "interface", "staff", "configs", "config.yaml"),
		"server:\n  http:\n    address: \"127.0.0.1:8081\"\n")
	writeFile(t, filepath.Join(root, "deploy", "compose", "services", "staff.yml"),
		"image: layout/staff\n")
	return root
}

// newTestProjectRoot creates a temporary project with a go.mod and changes
// the working directory to its root.
func newTestProjectRoot(t *testing.T, module string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module "+module+"\n\ngo 1.27.4\n")
	t.Chdir(root)
	return root
}

// mustWriteAppFile writes one file inside an existing app directory.
func mustWriteAppFile(t *testing.T, root, app, rel, content string) {
	t.Helper()
	writeFile(t, filepath.Join(root, "app", app, filepath.FromSlash(rel)), content)
}

func TestInitRegistersProjectAndApps(t *testing.T) {
	root := initProject(t)
	stdout, _, code := runInit(t, "init")
	if code != 0 {
		t.Fatalf("project init exit code = %d, want 0; stdout:\n%s", code, stdout)
	}

	want := `schema = 1

[project]
name = "xianke"

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "xianke/fulfillment"

[[app]]
name = "staff"
layer = "interface"
port = 8081
image = "layout/staff"
`
	got := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	if got != want {
		t.Errorf("kratos-kit.toml =\n%s\nwant\n%s", got, want)
	}

	if !strings.Contains(stdout, "Project: xianke") || !strings.Contains(stdout, "Apps: 2") {
		t.Errorf("summary does not report the registration:\n%s", stdout)
	}
}

func TestInitDefaultsWhenConfigsAndComposeAreMissing(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/xianke\n\ngo 1.27.4\n")
	if err := os.MkdirAll(filepath.Join(root, "app", "service", "demo", "configs"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Chdir(root)

	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("project init exit code = %d, want 0", code)
	}
	got := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	want := `schema = 1

[project]
name = "xianke"

[[app]]
name = "demo"
layer = "service"
port = 9000
image = "xianke/demo"
`
	if got != want {
		t.Errorf("kratos-kit.toml =\n%s\nwant\n%s", got, want)
	}
}

func TestInitPinsLocalLayoutRelativeToProjectRoot(t *testing.T) {
	root := initProject(t)
	layout := t.TempDir()
	writeFile(t, filepath.Join(layout, "go.mod"), "module github.com/dxinli/layout\n\ngo 1.27.4\n")
	runGit(t, layout, "init", "-q")
	runGit(t, layout, "config", "user.email", "fixture@example.com")
	runGit(t, layout, "config", "user.name", "Fixture")
	runGit(t, layout, "add", "-A")
	runGit(t, layout, "commit", "-q", "-m", "fixture")

	if _, _, code := runInit(t, "init", "--layout", layout); code != 0 {
		t.Fatalf("project init --layout exit code = %d, want 0", code)
	}
	got := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	if !strings.Contains(got, "layout = \"") || !strings.Contains(got, "layout = \"../") {
		t.Errorf("local layout not recorded relative to the project root:\n%s", got)
	}
	if strings.Contains(got, "ref =") || strings.Contains(got, "commit =") {
		t.Errorf("local layout recorded ref/commit:\n%s", got)
	}
}

func TestInitRefusesExistingMetadata(t *testing.T) {
	root := initProject(t)
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("first init exit code = %d, want 0", code)
	}
	_, stderr, code := runInit(t, "init")
	if code == 0 {
		t.Fatal("second init succeeded, want refusal")
	}
	if !strings.Contains(stderr, "already exists") {
		t.Errorf("stderr = %q, want an already-exists refusal", stderr)
	}
	data, err := os.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if !bytes.Equal(data, []byte(mustRead(t, filepath.Join(root, "kratos-kit.toml")))) {
		t.Fatal("metadata changed on re-init")
	}
}

func TestInitRejectsInvalidAppDirectory(t *testing.T) {
	root := initProject(t)
	writeFile(t, filepath.Join(root, "app", "service", "BadName"), "")
	_ = os.Remove(filepath.Join(root, "app", "service", "BadName"))
	if err := os.MkdirAll(filepath.Join(root, "app", "service", "BadName"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	_, stderr, code := runInit(t, "init")
	if code == 0 {
		t.Fatal("init with an invalid app directory succeeded, want an error")
	}
	if !strings.Contains(stderr, "BadName") {
		t.Errorf("stderr = %q, want the invalid name mentioned", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "kratos-kit.toml")); err == nil {
		t.Fatal("metadata written despite the invalid app directory")
	}
}

func TestInitRequiresProjectRoot(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	_, stderr, code := runInit(t, "init")
	if code == 0 {
		t.Fatal("init outside a project succeeded, want an error")
	}
	if !strings.Contains(stderr, "go.mod") {
		t.Errorf("stderr = %q, want a go.mod hint", stderr)
	}
}

func TestInitIdempotentReinitIsByteIdentical(t *testing.T) {
	root := initProject(t)
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("first init exit code = %d, want 0", code)
	}
	first := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	if err := os.Remove(filepath.Join(root, "kratos-kit.toml")); err != nil {
		t.Fatalf("remove metadata: %v", err)
	}
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("second init exit code = %d, want 0", code)
	}
	second := mustRead(t, filepath.Join(root, "kratos-kit.toml"))
	if first != second {
		t.Fatalf("re-init is not byte-identical:\n%s\n--- vs ---\n%s", first, second)
	}
}

func TestInitLeavesCodeUntouched(t *testing.T) {
	root := initProject(t)
	mustWriteAppFile(t, root, "service/fulfillment", "main.go", "package main\n")
	before := mustRead(t, filepath.Join(root, "app", "service", "fulfillment", "main.go"))
	if _, _, code := runInit(t, "init"); code != 0 {
		t.Fatalf("project init exit code = %d, want 0", code)
	}
	if after := mustRead(t, filepath.Join(root, "app", "service", "fulfillment", "main.go")); after != before {
		t.Errorf("project init modified app code:\n%s", after)
	}
}
