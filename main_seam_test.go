package main

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/tool"
)

// fakeToolRunner records every tool step the injected command performs, so the
// executeWith seam can be observed without real buf, wire or sqlc.
type fakeToolRunner struct {
	steps    []string
	requests []tool.Request

	// Optional failure and artifact knobs used by project new orchestration
	// tests. failStep fails the named tool step; when failAppDir is set it
	// fails only for requests targeting that app directory. writeArtifacts
	// writes plausible compile artifacts so generated trees can be asserted.
	failStep       string
	failAppDir     string
	writeArtifacts bool
}

func (f *fakeToolRunner) record(step string, req tool.Request) error {
	f.steps = append(f.steps, step)
	f.requests = append(f.requests, req)
	if step == f.failStep && (f.failAppDir == "" || req.AppDir == f.failAppDir) {
		return fmt.Errorf("fake runner failed at %s for %s", step, req.AppDir)
	}
	if f.writeArtifacts {
		f.writeMainArtifact(step, req)
	}
	return nil
}

func (f *fakeToolRunner) writeMainArtifact(step string, req tool.Request) {
	switch step {
	case "conf":
		writeQuiet(req.ProjectRoot, path.Join(req.AppDir, "internal", "conf", "conf.pb.go"), "// conf\n")
	case "api":
		name := path.Base(path.Dir(req.APIPath))
		transport := "_grpc"
		if strings.HasPrefix(req.AppDir, "app/interface") {
			transport = "_http"
		}
		writeQuiet(req.ProjectRoot, path.Join(req.APIPath, name+".pb.go"), "// api\n")
		writeQuiet(req.ProjectRoot, path.Join(req.APIPath, name+transport+".pb.go"), "// "+strings.TrimPrefix(transport, "_")+"\n")
	case "wire":
		writeQuiet(req.ProjectRoot, path.Join(req.AppDir, "cmd", "wire_gen.go"), "// wire\n")
	}
}

func (f *fakeToolRunner) Preflight(req tool.Request) error { return f.record("preflight", req) }
func (f *fakeToolRunner) GenerateConf(req tool.Request) error {
	return f.record("conf", req)
}
func (f *fakeToolRunner) GenerateAPI(req tool.Request) error { return f.record("api", req) }
func (f *fakeToolRunner) GenerateWire(req tool.Request) error {
	return f.record("wire", req)
}
func (f *fakeToolRunner) GenerateSchema(req tool.Request) error {
	return f.record("schema", req)
}
func (f *fakeToolRunner) Tidy(req tool.Request) error  { return f.record("tidy", req) }
func (f *fakeToolRunner) Build(req tool.Request) error { return f.record("build", req) }

// TestExecuteWithObservesAppNewToolCalls proves the injection seam: a command
// runs end to end through executeWith with fakes, and its tool-call sequence is
// observable without real buf, wire or sqlc.
func TestExecuteWithObservesAppNewToolCalls(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	writeMainFixture(t, root, "go.mod", "module example.com/demo\n\ngo 1.27.4\n")
	// app new refuses an unregistered project, so the fixture must carry the
	// registry `project new` would have written.
	writeMainFixture(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"demo\"\n")

	fake := &fakeToolRunner{}
	var stdout, stderr bytes.Buffer
	code := executeWith([]string{"app", "new", "demo", "--service"}, &stdout, &stderr, Deps{
		ToolRunner: fake,
	})
	if code != 0 {
		t.Fatalf("executeWith exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}

	want := []string{"preflight", "conf", "api", "tidy", "wire"}
	if !reflect.DeepEqual(fake.steps, want) {
		t.Fatalf("tool steps = %v, want %v", fake.steps, want)
	}
	wantReq := tool.Request{
		ProjectRoot: root,
		AppDir:      "app/service/demo",
		ConfPath:    "app/service/demo/internal/conf",
		APIPath:     "api/demo/v1",
	}
	if !reflect.DeepEqual(fake.requests[0], wantReq) {
		t.Errorf("request = %#v, want %#v", fake.requests[0], wantReq)
	}
	if !bytes.Contains(stdout.Bytes(), []byte("App: demo")) {
		t.Errorf("stdout does not report the generated app:\n%s", stdout.String())
	}
}

// TestExecuteKeepsWorkingWithProductionDeps pins the unchanged behavior of
// execute: it still produces the root command and a single error line.
func TestExecuteKeepsWorkingWithProductionDeps(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := execute([]string{"nope"}, &stdout, &stderr); code != 1 {
		t.Fatalf("execute nope exit code = %d, want 1", code)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("Error:")) {
		t.Errorf("stderr does not contain the error line:\n%s", stderr.String())
	}
}

// TestNewDepsWiresProductionImplementations pins production wiring at the seam.
func TestNewDepsWiresProductionImplementations(t *testing.T) {
	deps := NewDeps()
	if deps.ToolRunner == nil {
		t.Fatal("Deps.ToolRunner is nil, want the production runner")
	}
	if deps.Catalog == nil {
		t.Fatal("Deps.Catalog is nil, want the embedded catalog")
	}
}

func writeMainFixture(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// writeQuiet creates a fixture file for fake runner artifacts.
func writeQuiet(root, rel, content string) {
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(p, []byte(content), 0o644)
}
