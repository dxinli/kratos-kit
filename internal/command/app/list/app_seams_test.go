package list_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/component/componenttest"
)

// TestListCheckAppLifecycleSeams proves app list --check renders the
// app-params and app-servers seam fragments through the generic seam engine:
// a fresh install agrees, and deleting an inserted line is drift.
func TestListCheckAppLifecycleSeams(t *testing.T) {
	root := apptest.NewTestProject(t, "github.com/example/demo-project")
	catalog := componenttest.AppLifecycleCatalog(t)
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
	edited := componenttest.RemoveLine(t, string(data), "mqConsumer *data.MQConsumer,")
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
