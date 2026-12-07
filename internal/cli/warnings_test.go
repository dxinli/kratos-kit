package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewAdoptsUncommittedTrackedChanges(t *testing.T) {
	layout := newTestLayout(t)
	writeFile(t, filepath.Join(layout, "README.md"), "# layout\n\nwork in progress\n")
	target := newTestTarget(t, "uncommitted")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertFile(t, target, "README.md", "# uncommitted\n\nwork in progress\n")
}

func TestNewWarnsAboutDeletedTrackedFile(t *testing.T) {
	layout := newTestLayout(t)
	if err := os.Remove(filepath.Join(layout, "pkg", "keep.txt")); err != nil {
		t.Fatalf("remove tracked file: %v", err)
	}
	target := newTestTarget(t, "deleted")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stderr, "pkg/keep.txt")
	assertContains(t, stderr, "tracked file missing")
	assertMissing(t, target, "pkg/keep.txt")
}

func TestNewWarnsAboutUntrackedFile(t *testing.T) {
	layout := newTestLayout(t)
	writeFile(t, filepath.Join(layout, "untracked.txt"), "not committed\n")
	target := newTestTarget(t, "untracked")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stderr, "untracked.txt")
	assertContains(t, stderr, "not copied")
	assertMissing(t, target, "untracked.txt")
}

func TestNewWarnsAboutSubmoduleEntry(t *testing.T) {
	layout := newTestLayout(t)
	sha := runGit(t, layout, "rev-parse", "HEAD")
	runGit(t, layout, "update-index", "--add", "--cacheinfo", "160000,"+sha+",vendor/thing")
	target := newTestTarget(t, "submodule")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stderr, "submodule")
	assertContains(t, stderr, "vendor/thing")
	assertMissing(t, target, "vendor/thing")
}

func TestNewDoesNotWarnAboutDeletedExcludedFile(t *testing.T) {
	layout := newTestLayout(t)
	if err := os.Remove(filepath.Join(layout, "app", "example", "main.go")); err != nil {
		t.Fatalf("remove excluded tracked file: %v", err)
	}
	target := newTestTarget(t, "deleted-excluded")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Errorf("deleted excluded file produced warnings:\n%s", stderr)
	}
}
