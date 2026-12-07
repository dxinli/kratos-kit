package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newGitURLLayout builds a committed layout repository and returns a file://
// URL plus distinct refs, each with different content in copy-me.txt:
//
//	default HEAD -> "default head\n"
//	tag          -> "copy me\n"
//	branch       -> "feature tip\n"
//	commit       -> "feature branch\n"
//
// The commit ref is an intermediate commit that no branch or tag points at.
type gitURLLayout struct {
	url    string
	tag    string
	branch string
	commit string
}

func newGitURLLayout(t *testing.T) gitURLLayout {
	t.Helper()
	root := newTestLayout(t)
	defaultBranch := runGit(t, root, "rev-parse", "--abbrev-ref", "HEAD")

	runGit(t, root, "tag", "v1.0.0")

	runGit(t, root, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(root, "copy-me.txt"), "feature branch\n")
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-q", "-m", "feature")
	commit := runGit(t, root, "rev-parse", "HEAD")

	writeFile(t, filepath.Join(root, "copy-me.txt"), "feature tip\n")
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-q", "-m", "feature tip")

	runGit(t, root, "checkout", "-q", defaultBranch)
	writeFile(t, filepath.Join(root, "copy-me.txt"), "default head\n")
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-q", "-m", "default head")

	return gitURLLayout{
		url:    "file://" + filepath.ToSlash(root),
		tag:    "v1.0.0",
		branch: "feature",
		commit: commit,
	}
}

func TestNewClonesGitURLLayoutAtDefaultHead(t *testing.T) {
	layout := newGitURLLayout(t)
	target := newTestTarget(t, "remote-default")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout.url,
		"--module", "github.com/example/remote",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "copy-me.txt", "default head\n")
	assertFile(t, target, "pkg/keep.txt", "keep me\n")
	assertMissing(t, target, "app/example/main.go")
	assertEmptyDir(t, target, "app")

	assertContains(t, stdout, "Layout: git")
	assertContains(t, stdout, layout.url)
	assertContains(t, stdout, "default HEAD")
}

func TestNewClonesGitURLLayoutAtBranch(t *testing.T) {
	layout := newGitURLLayout(t)
	target := newTestTarget(t, "remote-branch")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout.url,
		"--ref", layout.branch,
		"--module", "github.com/example/remote",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "copy-me.txt", "feature tip\n")
	assertContains(t, stdout, "Layout: git")
	assertContains(t, stdout, layout.url)
	assertContains(t, stdout, "ref: "+layout.branch)
}

func TestNewClonesGitURLLayoutAtTag(t *testing.T) {
	layout := newGitURLLayout(t)
	target := newTestTarget(t, "remote-tag")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout.url,
		"--ref", layout.tag,
		"--module", "github.com/example/remote",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "copy-me.txt", "copy me\n")
	assertContains(t, stdout, "ref: "+layout.tag)
}

func TestNewClonesGitURLLayoutAtCommit(t *testing.T) {
	layout := newGitURLLayout(t)
	target := newTestTarget(t, "remote-commit")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout.url,
		"--ref", layout.commit,
		"--module", "github.com/example/remote",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "copy-me.txt", "feature branch\n")
	assertContains(t, stdout, "ref: "+layout.commit)
}

func TestNewRejectsMissingGitRef(t *testing.T) {
	layout := newGitURLLayout(t)
	target := newTestTarget(t, "missing-ref")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout.url,
		"--ref", "does-not-exist",
		"--module", "github.com/example/remote",
	)
	if code == 0 {
		t.Fatal("exit code = 0, want failure")
	}
	assertContains(t, stderr, "--ref")
	assertContains(t, stderr, "does-not-exist")
	assertContains(t, stderr, layout.url)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("target was created before ref validation: %v", err)
	}
}

func TestNewCleansUpTemporaryGitClone(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		layout := newGitURLLayout(t)
		target := newTestTarget(t, "cleanup-success")
		tmpRoot := t.TempDir()
		t.Setenv("TMPDIR", tmpRoot)

		_, stderr, code := run(t,
			"new", target,
			"--layout", layout.url,
			"--ref", layout.branch,
			"--module", "github.com/example/remote",
		)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
		}
		assertEmptyDir(t, tmpRoot, ".")
	})

	t.Run("failure", func(t *testing.T) {
		layout := newGitURLLayout(t)
		target := newTestTarget(t, "cleanup-failure")
		tmpRoot := t.TempDir()
		t.Setenv("TMPDIR", tmpRoot)

		_, stderr, code := run(t,
			"new", target,
			"--layout", layout.url,
			"--ref", "does-not-exist",
			"--module", "github.com/example/remote",
		)
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "does-not-exist")
		assertEmptyDir(t, tmpRoot, ".")
	})
}

// TestNewRoutesSCPStyleGitURLToClone proves an SCP-style layout is cloned rather
// than mistaken for a local work tree. The clone is made to fail deterministically
// without touching the network by replacing ssh with /bin/false.
func TestNewRoutesSCPStyleGitURLToClone(t *testing.T) {
	cases := []string{
		"user@127.0.0.1:org/repo",
		"127.0.0.1:org/repo",
	}
	for _, layoutURL := range cases {
		t.Run(layoutURL, func(t *testing.T) {
			target := newTestTarget(t, "scp-url")
			t.Setenv("GIT_SSH_COMMAND", "/bin/false")
			t.Setenv("GIT_TERMINAL_PROMPT", "0")

			_, stderr, code := run(t,
				"new", target,
				"--layout", layoutURL,
				"--module", "github.com/example/project",
			)
			if code == 0 {
				t.Fatal("exit code = 0, want failure")
			}
			if strings.Contains(stderr, "not a git work tree") {
				t.Fatalf("SCP-style layout %q was treated as a local work tree:\n%s", layoutURL, stderr)
			}
			assertContains(t, stderr, "clone")
			assertContains(t, stderr, layoutURL)
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Errorf("target was created before clone failure: %v", err)
			}
		})
	}
}

func TestNewFailsClearlyWhenGitIsNotExecutable(t *testing.T) {
	t.Run("git url layout", func(t *testing.T) {
		layout := newGitURLLayout(t)
		target := newTestTarget(t, "no-git-url")
		t.Setenv("PATH", t.TempDir())

		_, stderr, code := run(t,
			"new", target,
			"--layout", layout.url,
			"--module", "github.com/example/remote",
		)
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "git")
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("target was created: %v", err)
		}
	})

	t.Run("local layout", func(t *testing.T) {
		layout := newTestLayout(t)
		target := newTestTarget(t, "no-git-local")
		t.Setenv("PATH", t.TempDir())

		_, stderr, code := run(t,
			"new", target,
			"--layout", layout,
			"--module", "github.com/example/remote",
		)
		if code == 0 {
			t.Fatal("exit code = 0, want failure")
		}
		assertContains(t, stderr, "git")
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("target was created: %v", err)
		}
	})
}
