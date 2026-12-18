package list_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/component"
)

// appLifecycleCatalog returns a fixture catalog whose component fills the
// service app's app-params and app-servers seams.
func appLifecycleCatalog(t *testing.T) *component.Service {
	t.Helper()
	catalog, err := component.LoadCatalog(fstest.MapFS{
		"mqtest/component.toml": {Data: []byte(`schema = 1
name = "mqtest"
category = "data"
layers = ["service"]
description = "fixture component for service app lifecycle seams"
seams = [
  { target = "cmd/main.go", marker = "app-params", template = "seams/app-params.txt.tmpl" },
  { target = "cmd/main.go", marker = "app-servers", template = "seams/app-servers.txt.tmpl" },
]
`)},
		"mqtest/seams/app-params.txt.tmpl":  {Data: []byte("mqConsumer *data.MQConsumer,")},
		"mqtest/seams/app-servers.txt.tmpl": {Data: []byte("mqConsumer,")},
	})
	if err != nil {
		t.Fatalf("load fixture catalog: %v", err)
	}
	return catalog
}

// TestListCheckAppLifecycleSeams proves app list --check renders the
// app-params and app-servers seam fragments through the generic seam engine:
// a fresh install agrees, and deleting an inserted line is drift.
func TestListCheckAppLifecycleSeams(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	catalog := appLifecycleCatalog(t)
	runner := &apptest.FakeToolRunner{T: t, WriteArtifacts: true}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if _, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "component", "add", "demo", "mqtest"); code != 0 {
		t.Fatalf("component add exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	stdout, stderr, code := apptest.RunWithCatalog(t, runner, catalog, "list", "--check")
	if code != 0 {
		t.Fatalf("app list --check exit code = %d, want 0; stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	mainPath := filepath.Join(root, "app", "service", "demo", "cmd", "main.go")
	data, err := os.ReadFile(mainPath)
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	edited := dropLine(t, string(data), "mqConsumer *data.MQConsumer,")
	if err := os.WriteFile(mainPath, []byte(edited), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}

	_, stderr, code = apptest.RunWithCatalog(t, runner, catalog, "list", "--check")
	if code == 0 {
		t.Fatal("app list --check passed after the app-params fragment was removed")
	}
	if !strings.Contains(stderr, "kratos-kit:app-params") {
		t.Errorf("stderr lacks the missing app-params seam:\n%s", stderr)
	}
}

// dropLine removes the first line containing needle, failing when none match.
func dropLine(t *testing.T, content, needle string) string {
	t.Helper()
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	removed := false
	for _, line := range lines {
		if !removed && strings.Contains(line, needle) {
			removed = true
			continue
		}
		out = append(out, line)
	}
	if !removed {
		t.Fatalf("no line contains %q:\n%s", needle, content)
	}
	return strings.Join(out, "\n")
}
