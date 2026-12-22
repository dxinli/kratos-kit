package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/dxinli/kratos-kit/internal/component"
)

// runMainAt executes the root command through the executeWith seam with an
// optional fake tool runner and component catalog (the embedded catalog by
// default). Root command test helpers delegate here so the seam wiring stays
// consistent.
func runMainAt(t *testing.T, fake *fakeToolRunner, catalog component.Catalog, args ...string) (string, string, int) {
	t.Helper()
	if catalog == nil {
		catalog = &component.EmbeddedCatalog{}
	}
	var stdout, stderr bytes.Buffer
	code := executeWith(args, &stdout, &stderr, Deps{ToolRunner: fake, Catalog: catalog})
	return stdout.String(), stderr.String(), code
}

func TestProjectRegistersNewAndInitCommands(t *testing.T) {
	root := newRootCmd(NewDeps())
	var project *cobra.Command
	for _, cmd := range root.Commands() {
		if cmd.Name() == "project" {
			project = cmd
			break
		}
	}
	if project == nil {
		t.Fatal("project command is not registered on the root command")
	}
	for _, name := range []string{"new", "init"} {
		found := false
		for _, cmd := range project.Commands() {
			if cmd.Name() == name {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("project command does not register %q", name)
		}
	}
}

func TestRootRegistersAppCommand(t *testing.T) {
	root := newRootCmd(NewDeps())
	for _, cmd := range root.Commands() {
		if cmd.Name() == "app" {
			return
		}
	}
	t.Fatalf("app command is not registered on the root command")
}

func TestExecuteHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("execute --help exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "project") {
		t.Errorf("help output does not list project:\n%s", stdout.String())
	}
}

func TestExecuteProjectHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"project", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("execute project --help exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	for _, name := range []string{"new", "init"} {
		if !strings.Contains(stdout.String(), name) {
			t.Errorf("project help output does not list %s:\n%s", name, stdout.String())
		}
	}
}

func TestExecuteProjectNewHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"project", "new", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("execute project new --help exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "--layout") {
		t.Errorf("project new help output does not list --layout:\n%s", stdout.String())
	}
}

func TestExecuteAppHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"app", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("execute app --help exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "new") {
		t.Errorf("app help output does not list new:\n%s", stdout.String())
	}
}

func TestExecuteAppNewHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"app", "new", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("execute app new --help exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	for _, flag := range []string{"--service", "--interface", "--grpc-port", "--http-port", "--image-prefix"} {
		if !strings.Contains(stdout.String(), flag) {
			t.Errorf("app new help output does not list %s:\n%s", flag, stdout.String())
		}
	}
}

func TestExecuteAppUnknownSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"app", "nope"}, &stdout, &stderr); code != 1 {
		t.Fatalf("execute app nope exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "Error:") {
		t.Errorf("stderr does not contain the error line:\n%s", stderr.String())
	}
}

func TestExecuteUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"nope"}, &stdout, &stderr); code != 1 {
		t.Fatalf("execute nope exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "Error:") {
		t.Errorf("stderr does not contain the error line:\n%s", stderr.String())
	}
}
