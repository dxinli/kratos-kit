package new

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func testTemplateData(l layer) templateData {
	return newTemplateData("demo", "github.com/example/demo-project", l, "example", 9000, 8080, "1.27")
}

func testTemplateFS() fstest.MapFS {
	return fstest.MapFS{
		"app/base/note.txt.tmpl": {
			Data: []byte("base {{.Name}}"),
		},
		"app/service/note.txt.tmpl": {
			Data: []byte("service {{.Name}}"),
		},
		"api/{{.Name}}/v1/{{.Name}}.proto.tmpl": {
			Data: []byte("package {{.ProtoPkg}}.v1;\n"),
		},
		"compose/service.yml.tmpl": {
			Data: []byte("services:\n  {{.Name}}:\n    image: {{.ImagePrefix}}/{{.Name}}:dev\n"),
		},
		"docker/service.Dockerfile.tmpl": {
			Data: []byte("FROM golang:{{.GoVersion}}\nEXPOSE {{.GRPCPort}}\n"),
		},
	}
}

func filesOf(plan *outputPlan) map[string]string {
	files := make(map[string]string, len(plan.files))
	for _, file := range plan.files {
		files[file.path] = string(file.data)
	}
	return files
}

func TestBuildPlanOverlaysLayerAndRendersPaths(t *testing.T) {
	plan, err := buildPlan(testTemplateFS(), testTemplateData(layerService))
	if err != nil {
		t.Fatalf("buildPlan: %v", err)
	}

	want := map[string]string{
		"app/service/demo/note.txt":        "service demo",
		"api/demo/v1/demo.proto":           "package demo.v1;\n",
		"deploy/compose/services/demo.yml": "services:\n  demo:\n    image: example/demo:dev\n",
		"deploy/docker/demo.Dockerfile":    "FROM golang:1.27\nEXPOSE 9000\n",
	}
	got := filesOf(plan)
	for path, content := range want {
		if got[path] != content {
			t.Errorf("%s content = %q, want %q", path, got[path], content)
		}
	}
	if len(got) != len(want) {
		t.Errorf("plan has %d files, want %d: %v", len(got), len(want), got)
	}

	if len(plan.files) == 0 {
		t.Fatal("plan has no files")
	}
}

func TestBuildPlanAdminReusesServiceTemplates(t *testing.T) {
	plan, err := buildPlan(testTemplateFS(), testTemplateData(layerAdmin))
	if err != nil {
		t.Fatalf("buildPlan: %v", err)
	}

	want := map[string]string{
		"app/admin/demo/note.txt":          "service demo",
		"api/demo/v1/demo.proto":           "package demo.v1;\n",
		"deploy/compose/services/demo.yml": "services:\n  demo:\n    image: example/demo:dev\n",
		"deploy/docker/demo.Dockerfile":    "FROM golang:1.27\nEXPOSE 9000\n",
	}
	got := filesOf(plan)
	for path, content := range want {
		if got[path] != content {
			t.Errorf("%s content = %q, want %q", path, got[path], content)
		}
	}
	if len(got) != len(want) {
		t.Errorf("plan has %d files, want %d: %v", len(got), len(want), got)
	}
}

func TestBuildPlanRunsGoFmt(t *testing.T) {
	fsys := testTemplateFS()
	fsys["app/base/thing.go.tmpl"] = &fstest.MapFile{Data: []byte("package base\nfunc  Thing( ){}\n")}

	plan, err := buildPlan(fsys, testTemplateData(layerService))
	if err != nil {
		t.Fatalf("buildPlan: %v", err)
	}
	got := filesOf(plan)["app/service/demo/thing.go"]
	if got != "package base\n\nfunc Thing() {}\n" {
		t.Errorf("gofmt output = %q, want %q", got, "package base\n\nfunc Thing() {}\n")
	}
}

func TestBuildPlanMissingKeyFails(t *testing.T) {
	fsys := testTemplateFS()
	fsys["app/base/bad.txt.tmpl"] = &fstest.MapFile{Data: []byte("{{.Missing}}")}

	_, err := buildPlan(fsys, testTemplateData(layerService))
	if err == nil {
		t.Fatal("buildPlan succeeded, want missing-key error")
	}
	if !strings.Contains(err.Error(), "Missing") {
		t.Errorf("error = %v, want it to name the missing key", err)
	}
}

func TestRenderFailureLeavesNoFiles(t *testing.T) {
	fsys := testTemplateFS()
	fsys["app/base/bad.txt.tmpl"] = &fstest.MapFile{Data: []byte("{{.Missing}}")}
	root := t.TempDir()

	if _, err := generate(fsys, root, testTemplateData(layerService)); err == nil {
		t.Fatal("generate succeeded, want render error")
	}
	assertRootEmpty(t, root)
}

func TestWriteErrorRollsBackPartialTree(t *testing.T) {
	root := t.TempDir()
	// Make the last-sorted output (the Compose fragment) a directory so
	// writing it fails after earlier files have been written.
	blocker := filepath.Join(root, "deploy", "compose", "services", "demo.yml")
	if err := os.MkdirAll(blocker, 0o755); err != nil {
		t.Fatalf("create blocker: %v", err)
	}

	if _, err := generate(testTemplateFS(), root, testTemplateData(layerService)); err == nil {
		t.Fatal("generate succeeded, want write error")
	}

	for _, rel := range []string{"app", "api"} {
		if _, err := os.Lstat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Errorf("%s remains after rollback: %v", rel, err)
		}
	}
	if _, err := os.Stat(blocker); err != nil {
		t.Errorf("pre-existing blocker was removed: %v", err)
	}
}

func assertRootEmpty(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read root: %v", err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Errorf("root is not empty after failure: %v", names)
	}
}
