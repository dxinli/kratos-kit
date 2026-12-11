// Package apptest holds the shared black-box test harness for the app command
// tree: a recording tool runner, project fixtures and assertion helpers. It
// imports the app group, so only external test packages (package x_test) may
// use it.
package apptest

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// FakeToolRunner records every tool step a command performs and can fail at a
// named step. It writes plausible artifacts on success so tests can assert
// both the tool-call contract and the files a successful run leaves behind.
type FakeToolRunner struct {
	T              *testing.T
	FailAt         string
	WriteArtifacts bool
	Steps          []string
	Requests       []tool.Request
}

func (f *FakeToolRunner) run(step string, req tool.Request) error {
	f.Steps = append(f.Steps, step)
	f.Requests = append(f.Requests, req)
	if f.FailAt == step {
		return fmt.Errorf("fake runner failed at %s", step)
	}
	if f.WriteArtifacts {
		f.writeArtifact(step, req)
	}
	return nil
}

func (f *FakeToolRunner) Preflight(req tool.Request) error { return f.run("preflight", req) }

func (f *FakeToolRunner) GenerateConf(req tool.Request) error { return f.run("conf", req) }

func (f *FakeToolRunner) GenerateAPI(req tool.Request) error { return f.run("api", req) }

func (f *FakeToolRunner) GenerateWire(req tool.Request) error { return f.run("wire", req) }

func (f *FakeToolRunner) GenerateSchema(req tool.Request) error { return f.run("schema", req) }

func (f *FakeToolRunner) Tidy(req tool.Request) error { return f.run("tidy", req) }

func (f *FakeToolRunner) Build(req tool.Request) error { return f.run("build", req) }

func (f *FakeToolRunner) writeArtifact(step string, req tool.Request) {
	f.T.Helper()
	var files [][2]string
	switch step {
	case "conf":
		files = [][2]string{{path.Join(req.AppDir, "internal", "conf", "conf.pb.go"), "// conf\n"}}
	case "api":
		transport := "_grpc"
		if strings.HasPrefix(req.AppDir, "app/interface") {
			transport = "_http"
		}
		files = [][2]string{
			{path.Join(req.APIPath, "demo.pb.go"), "// api\n"},
			{path.Join(req.APIPath, "demo"+transport+".pb.go"), "// " + strings.TrimPrefix(transport, "_") + "\n"},
		}
	case "wire":
		files = [][2]string{{path.Join(req.AppDir, "cmd", "wire_gen.go"), "// wire\n"}}
	}
	for _, file := range files {
		WriteFile(f.T, req.ProjectRoot, file[0], file[1])
	}
}

// Run executes the app command group with a no-op runner, mirroring the root's
// error handling: errors become exit code 1 and a single "Error:" line.
func Run(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	return RunWith(t, &FakeToolRunner{T: t}, args...)
}

// RunWith executes the app command group with the given tool runner.
func RunWith(t *testing.T, runner tool.ToolRunner, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	return RunWithCatalog(t, runner, FakeAppCatalog{}, args...)
}

// RunWithCatalog executes the app command group with an injected catalog too.
func RunWithCatalog(t *testing.T, runner tool.ToolRunner, catalog component.Catalog, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := app.NewCommand(runner, catalog)
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors = true
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(&errOut, "Error: %v\n", err)
		code = 1
	}
	return out.String(), errOut.String(), code
}

// NewTestProject creates a temporary project with a go.mod, the project
// registry `project new` would have written, and changes the working directory to its
// root. Tests using it must not call t.Parallel.
func NewTestProject(t *testing.T, module string) string {
	t.Helper()
	root := t.TempDir()
	WriteFile(t, root, "go.mod", "module "+module+"\n\ngo 1.27.4\n")
	// app new loads the registry before writing anything, so the project must
	// be registered exactly like one created by `project new`.
	WriteFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo-project\"\n")
	t.Chdir(root)
	return root
}

// MustGetwd returns the current working directory or fails the test.
func MustGetwd(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return wd
}

// WriteFile writes content to root/rel, creating parents.
func WriteFile(t *testing.T, root, rel, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(target), err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", target, err)
	}
}

// MustRead reads path or fails the test.
func MustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// AssertFile asserts that root/rel has exactly the wanted content.
func AssertFile(t *testing.T, root, rel, want string) {
	t.Helper()
	got := MustRead(t, filepath.Join(root, filepath.FromSlash(rel)))
	if got != want {
		t.Fatalf("%s content:\n--- got ---\n%s\n--- want ---\n%s", rel, got, want)
	}
}

// AssertMissing asserts that root/rel does not exist.
func AssertMissing(t *testing.T, root, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
		t.Fatalf("%s exists, want missing (err=%v)", rel, err)
	}
}

// AssertContains asserts that haystack contains needle.
func AssertContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Fatalf("output does not contain %q:\n%s", needle, haystack)
	}
}

// AssertNotContains asserts that haystack does not contain needle.
func AssertNotContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Fatalf("output unexpectedly contains %q:\n%s", needle, haystack)
	}
}

// FakeAppCatalog is the permissive catalog used when a test does not care
// about component metadata.
type FakeAppCatalog struct{}

// fakeComponents are the v1 component names the permissive catalog reports.
var fakeComponents = []string{"postgres", "sqlc", "redis", "grpc-client"}

func (FakeAppCatalog) Components() []string {
	return append([]string(nil), fakeComponents...)
}

func (FakeAppCatalog) Known(name string) (bool, error) {
	for _, c := range fakeComponents {
		if c == name {
			return true, nil
		}
	}
	return false, nil
}

func (FakeAppCatalog) Open(name string) (fs.FS, error) {
	return nil, fmt.Errorf("fake catalog has no files for %q", name)
}

func (FakeAppCatalog) Manifest(name string) (component.Manifest, error) {
	return component.Manifest{Name: name}, nil
}
