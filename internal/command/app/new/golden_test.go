package new_test

import (
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/app/internal/apptest"
	"github.com/dxinli/kratos-kit/internal/testtree"
)

// TestNewGoldenServiceSource compares the whole generated service source tree
// with a checked-in manifest. The no-op fake runner keeps compile artifacts out
// of the tree: goldens cover source only, never tool output. Run with -update to
// rewrite the golden.
func TestNewGoldenServiceSource(t *testing.T) {
	// Resolve the golden before changing the working directory to the project.
	golden, err := filepath.Abs(filepath.Join("testdata", "golden", "service-source.txt"))
	if err != nil {
		t.Fatalf("resolve golden path: %v", err)
	}
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	if _, stderr, code := apptest.Run(t, "new", "demo", "--service"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	got := testtree.Render(t, root, "go test ./internal/command/app/new -run TestNewGoldenServiceSource -update")
	testtree.Compare(t, golden, got)
}

// TestNewGoldenInterfaceSource compares the whole generated interface source
// tree with a checked-in manifest. The no-op fake runner keeps compile artifacts
// out of the tree: goldens cover source only, never tool output. Run with -update
// to rewrite the golden.
func TestNewGoldenInterfaceSource(t *testing.T) {
	golden, err := filepath.Abs(filepath.Join("testdata", "golden", "interface-source.txt"))
	if err != nil {
		t.Fatalf("resolve golden path: %v", err)
	}
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	if _, stderr, code := apptest.Run(t, "new", "demo", "--interface"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	got := testtree.Render(t, root, "go test ./internal/command/app/new -run TestNewGoldenInterfaceSource -update")
	testtree.Compare(t, golden, got)
}

// TestNewGoldenAdminSource compares the whole generated admin source tree
// with a checked-in manifest. Admin reuses the service templates, so the tree
// differs from service only in the app/admin output path and layer metadata.
func TestNewGoldenAdminSource(t *testing.T) {
	golden, err := filepath.Abs(filepath.Join("testdata", "golden", "admin-source.txt"))
	if err != nil {
		t.Fatalf("resolve golden path: %v", err)
	}
	root := apptest.NewTestProject(t, "github.com/example/demo-project")

	if _, stderr, code := apptest.Run(t, "new", "demo", "--admin"); code != 0 {
		t.Fatalf("app new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	got := testtree.Render(t, root, "go test ./internal/command/app/new -run TestNewGoldenAdminSource -update")
	testtree.Compare(t, golden, got)
}
