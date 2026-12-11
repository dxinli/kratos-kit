package api

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/tool"
)

// genModule is the module path gen api fixture projects use.
const genModule = "github.com/example/demo"

// fakeRunner records every tool step a gen api command performs and can fail
// at a named step; it writes plausible artifacts so tests can assert both the
// tool-call contract and the files a successful run leaves behind.
type fakeRunner struct {
	t              *testing.T
	failAt         string
	writeArtifacts bool
	steps          []string
	requests       []tool.Request
}

func (f *fakeRunner) run(step string, req tool.Request) error {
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

func (f *fakeRunner) Preflight(req tool.Request) error { return f.run("preflight", req) }
func (f *fakeRunner) GenerateConf(req tool.Request) error {
	return f.run("conf", req)
}
func (f *fakeRunner) GenerateAPI(req tool.Request) error { return f.run("api", req) }
func (f *fakeRunner) GenerateWire(req tool.Request) error {
	return f.run("wire", req)
}
func (f *fakeRunner) GenerateSchema(req tool.Request) error { return f.run("schema", req) }
func (f *fakeRunner) Tidy(req tool.Request) error           { return f.run("tidy", req) }
func (f *fakeRunner) Build(req tool.Request) error          { return f.run("build", req) }

func (f *fakeRunner) writeArtifact(step string, req tool.Request) {
	f.t.Helper()
	switch step {
	case "conf":
		writeGenTestFile(f.t, req.ProjectRoot, filepath.Join(req.AppDir, "internal", "conf", "conf.pb.go"), "// conf\n")
	case "wire":
		writeGenTestFile(f.t, req.ProjectRoot, filepath.Join(req.AppDir, "cmd", "wire_gen.go"), "// wire\n")
	}
}

// writeGenTestFile writes a fixture file, creating parent directories.
func writeGenTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// mustRead2 reads a file and fails the test when it is missing.
func mustRead2(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// assertContains2 asserts that haystack contains needle.
func assertContains2(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("output does not contain %q:\n%s", needle, haystack)
	}
}

// readOptional returns the file content and whether it exists.
func readOptional(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// treeSnapshot2 renders the project tree as path=hash lines so idempotency
// tests compare whole trees.
func treeSnapshot2(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if entry.IsDir() {
				b.WriteString(path + "/\n")
				walk(path)
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			b.WriteString(path + "=" + fmt.Sprintf("%x", data) + "\n")
		}
	}
	walk(root)
	return b.String()
}

// projectSnapshot renders every file of a project as "path=content" lines,
// including protos and generated artifacts, so rollback tests compare the
// whole tree.
func projectSnapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		b.WriteString(filepath.ToSlash(rel) + "=" + string(data) + "\n")
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return b.String()
}
