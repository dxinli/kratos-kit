package snapshot_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/snapshot"
)

// TestRestoreReturnsTreeToSnapshot pins the rollback contract: modified and
// deleted files get their old bytes back (including the executable bit),
// symlinks are recreated, files and directories created since the snapshot are
// removed, and a named file created from nothing is removed while an existing
// one is restored.
func TestRestoreReturnsTreeToSnapshot(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app", "service", "demo")
	writeFile(t, filepath.Join(app, "keep.txt"), "original\n", 0o644)
	writeFile(t, filepath.Join(app, "run.sh"), "#!/bin/sh\n", 0o755)
	if err := os.Symlink("keep.txt", filepath.Join(app, "link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	writeFile(t, filepath.Join(root, "go.sum"), "before\n", 0o644)

	snap := snapshot.Take(root, []string{"app/service/demo"}, []string{"go.sum", "mise.toml"})

	// Simulate a run: modify, delete, create files, create a directory, and
	// create a named root file from nothing.
	writeFile(t, filepath.Join(app, "keep.txt"), "modified\n", 0o644)
	if err := os.Remove(filepath.Join(app, "run.sh")); err != nil {
		t.Fatalf("remove run.sh: %v", err)
	}
	writeFile(t, filepath.Join(app, "new", "artifact.pb.go"), "new\n", 0o644)
	writeFile(t, filepath.Join(root, "go.sum"), "after tidy\n", 0o644)
	writeFile(t, filepath.Join(root, "mise.toml"), "[tools]\n", 0o644)

	if err := snap.Restore(); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	if got := readFile(t, filepath.Join(app, "keep.txt")); got != "original\n" {
		t.Errorf("keep.txt = %q, want the original content", got)
	}
	info, err := os.Stat(filepath.Join(app, "run.sh"))
	if err != nil {
		t.Fatalf("stat run.sh: %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("run.sh mode = %v, want 0755", info.Mode().Perm())
	}
	if target, err := os.Readlink(filepath.Join(app, "link")); err != nil || target != "keep.txt" {
		t.Errorf("link target = %q (err %v), want keep.txt", target, err)
	}
	if _, err := os.Stat(filepath.Join(app, "new", "artifact.pb.go")); !os.IsNotExist(err) {
		t.Errorf("artifact created by the run survived rollback: %v", err)
	}
	if _, err := os.Stat(filepath.Join(app, "new")); !os.IsNotExist(err) {
		t.Errorf("directory created by the run survived rollback")
	}
	if got := readFile(t, filepath.Join(root, "go.sum")); got != "before\n" {
		t.Errorf("go.sum = %q, want the pre-run content", got)
	}
	if _, err := os.Stat(filepath.Join(root, "mise.toml")); !os.IsNotExist(err) {
		t.Errorf("mise.toml created by the run survived rollback")
	}
}

// TestContentAndHas expose the pre-run lookup used by commands that compare a
// planned write against the file on disk.
func TestContentAndHas(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "app", "exists.go"), "package app\n", 0o644)
	snap := snapshot.Take(root, []string{"app"}, nil)

	if !snap.Has("app/exists.go") {
		t.Error("Has(existing) = false, want true")
	}
	if got, ok := snap.Content("app/exists.go"); !ok || string(got) != "package app\n" {
		t.Errorf("Content(existing) = %q, %v", got, ok)
	}
	if snap.Has("app/missing.go") {
		t.Error("Has(missing) = true, want false")
	}
	if _, ok := snap.Content("app/missing.go"); ok {
		t.Error("Content(missing) ok = true, want false")
	}
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}
