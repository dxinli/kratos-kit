package project_test

import (
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/testtree"
)

// TestNewGoldenSkeleton compares the whole generated target with a checked-in
// manifest: directory tree, regular file contents, executable bit, and symlink
// targets. Run with -update to rewrite the golden after an intentional change.
func TestNewGoldenSkeleton(t *testing.T) {
	layout := newTestLayout(t)
	target := filepath.Join(t.TempDir(), "golden-project")
	mustRunNew(t, layout, target, "github.com/example/golden-project")

	got := testtree.Render(t, target, "go test ./internal/command/project -run TestNewGoldenSkeleton -update")
	testtree.Compare(t, filepath.Join("testdata", "golden", "new-skeleton.txt"), got)
}
