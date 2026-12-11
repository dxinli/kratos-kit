package new

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/tool"
)

// fakeToolRunner records every tool step a command performs and can fail at a
// named step. It writes plausible artifacts on success so tests can assert
// both the tool-call contract and the files a successful run leaves behind.
type fakeToolRunner struct {
	t              *testing.T
	failAt         string
	writeArtifacts bool
	steps          []string
	requests       []tool.Request
}

func (f *fakeToolRunner) run(step string, req tool.Request) error {
	f.steps = append(f.steps, step)
	f.requests = append(f.requests, req)
	if f.failAt == step {
		return fmt.Errorf("fake runner failed at %s", step)
	}
	if f.writeArtifacts {
		f.writeArtifact(step, req)
	}
	return nil
}

func (f *fakeToolRunner) Preflight(req tool.Request) error { return f.run("preflight", req) }

func (f *fakeToolRunner) GenerateConf(req tool.Request) error { return f.run("conf", req) }

func (f *fakeToolRunner) GenerateAPI(req tool.Request) error { return f.run("api", req) }

func (f *fakeToolRunner) GenerateWire(req tool.Request) error { return f.run("wire", req) }

func (f *fakeToolRunner) GenerateSchema(req tool.Request) error { return f.run("schema", req) }

func (f *fakeToolRunner) Tidy(req tool.Request) error { return f.run("tidy", req) }

func (f *fakeToolRunner) Build(req tool.Request) error { return f.run("build", req) }

func (f *fakeToolRunner) writeArtifact(step string, req tool.Request) {
	f.t.Helper()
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
		writeFile(f.t, req.ProjectRoot, file[0], file[1])
	}
}

// newTestProject creates a temporary project with a go.mod, the project
// registry `project new` would have written, and changes the working directory to its
// root.
func newTestProject(t *testing.T, module string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module "+module+"\n\ngo 1.27.4\n")
	writeFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo-project\"\n")
	t.Chdir(root)
	return root
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(target), err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", target, err)
	}
}

// runWith executes the app new command with the given tool runner, stripping
// the group prefix so call sites read like the former app group tests.
func runWith(t *testing.T, runner tool.ToolRunner, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	if len(args) > 0 && args[0] == "new" {
		args = args[1:]
	}
	var out, errOut bytes.Buffer
	cmd := NewCommand(runner)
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

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func assertFile(t *testing.T, root, rel, want string) {
	t.Helper()
	got := mustRead(t, filepath.Join(root, filepath.FromSlash(rel)))
	if got != want {
		t.Fatalf("%s content:\n--- got ---\n%s\n--- want ---\n%s", rel, got, want)
	}
}

func assertMissing(t *testing.T, root, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
		t.Fatalf("%s exists, want missing (err=%v)", rel, err)
	}
}

func assertContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Fatalf("output does not contain %q:\n%s", needle, haystack)
	}
}

func assertNotContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Fatalf("output unexpectedly contains %q:\n%s", needle, haystack)
	}
}
