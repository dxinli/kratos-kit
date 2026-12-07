package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewRequiresLayoutAndModule(t *testing.T) {
	t.Run("missing layout", func(t *testing.T) {
		target := newTestTarget(t, "missing-layout")
		_, stderr, code := run(t, "new", target, "--module", "github.com/example/project")
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "--layout")
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("target was created before validation: %v", err)
		}
	})

	t.Run("missing module", func(t *testing.T) {
		layout := newTestLayout(t)
		target := newTestTarget(t, "missing-module")
		_, stderr, code := run(t, "new", target, "--layout", layout)
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "--module")
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("target was created before validation: %v", err)
		}
	})
}

func TestNewRejectsInvalidFlagValuesBeforeWriting(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"invalid module", []string{"--module", "github.com/example/bad path"}, "--module"},
		{"invalid name", []string{"--module", "github.com/example/project", "--name", "Bad_Name"}, "--name"},
		{"invalid env prefix", []string{"--module", "github.com/example/project", "--env-prefix", "bad-prefix"}, "--env-prefix"},
		{"trailing underscore env prefix", []string{"--module", "github.com/example/project", "--env-prefix", "GOOD_"}, "--env-prefix"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			layout := newTestLayout(t)
			target := newTestTarget(t, "invalid")
			args := append([]string{"new", target, "--layout", layout}, tc.args...)
			_, stderr, code := run(t, args...)
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			assertContains(t, stderr, tc.wantErr)
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("target was created before validation: %v", err)
			}
		})
	}
}

func TestNewRejectsRefWithLocalLayout(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "with-ref")
	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
		"--ref", "main",
	)
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	assertContains(t, stderr, "--ref")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("target was created before validation: %v", err)
	}
}

func TestNewRequiresLayoutToBeGitWorkTreeRoot(t *testing.T) {
	t.Run("not a git work tree", func(t *testing.T) {
		layout := filepath.Join(t.TempDir(), "plain")
		copyTree(t, filepath.Join("testdata", "layout"), layout)
		target := newTestTarget(t, "not-git")
		_, stderr, code := run(t,
			"new", target,
			"--layout", layout,
			"--module", "github.com/example/project",
		)
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "not a git work tree")
	})

	t.Run("subdirectory of a work tree", func(t *testing.T) {
		layout := newTestLayout(t)
		sub := filepath.Join(layout, "sub")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatalf("mkdir sub: %v", err)
		}
		target := newTestTarget(t, "sub-layout")
		_, stderr, code := run(t,
			"new", target,
			"--layout", sub,
			"--module", "github.com/example/project",
		)
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "work tree root")
	})
}

func TestNewRejectsUnsafeTargets(t *testing.T) {
	t.Run("non-empty directory", func(t *testing.T) {
		layout := newTestLayout(t)
		target := newTestTarget(t, "non-empty")
		writeFile(t, filepath.Join(target, "keep.txt"), "keep\n")
		_, stderr, code := run(t,
			"new", target,
			"--layout", layout,
			"--module", "github.com/example/project",
		)
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "not empty")
		assertFile(t, target, "keep.txt", "keep\n")
		assertMissing(t, target, "go.mod")
	})

	t.Run("file target", func(t *testing.T) {
		layout := newTestLayout(t)
		target := newTestTarget(t, "target-file")
		writeFile(t, target, "existing\n")
		_, stderr, code := run(t,
			"new", target,
			"--layout", layout,
			"--module", "github.com/example/project",
		)
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "not a directory")
		assertFile(t, target, ".", "existing\n")
	})

	t.Run("target inside layout", func(t *testing.T) {
		layout := newTestLayout(t)
		target := filepath.Join(layout, "nested", "out")
		_, stderr, code := run(t,
			"new", target,
			"--layout", layout,
			"--module", "github.com/example/project",
		)
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "inside the layout")
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("target was created: %v", err)
		}
	})
}

func TestNewAllowsTargetWithOnlyGitDirectory(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "with-git")
	writeFile(t, filepath.Join(target, ".git", "HEAD"), "ref: refs/heads/main\n")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertFile(t, target, ".git/HEAD", "ref: refs/heads/main\n")
	assertFile(t, target, "go.mod", "module github.com/example/project\n\ngo 1.22\n")
}

func TestNewFailsOnSecondRun(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "twice")
	args := []string{"new", target, "--layout", layout, "--module", "github.com/example/project"}
	if _, stderr, code := run(t, args...); code != 0 {
		t.Fatalf("first run exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	_, stderr, code := run(t, args...)
	if code == 0 {
		t.Fatal("second run exit code = 0, want failure")
	}
	assertContains(t, stderr, "not empty")
}
