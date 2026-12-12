package layout_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/layout"
)

// TestResolveGitURLFetchesShallow pins that a git URL layout is fetched at
// depth 1 for every accepted ref form. A full clone would still resolve these
// refs, so the shallow assertions are what keep project new from downloading
// the layout history.
func TestResolveGitURLFetchesShallow(t *testing.T) {
	url, topic, tag, commit := layoutWithHistory(t)
	cases := []struct {
		name    string
		ref     string
		content string
	}{
		{name: "default head", ref: "", content: "topic tip\n"},
		{name: "branch", ref: topic, content: "topic tip\n"},
		{name: "tag", ref: tag, content: "root\n"},
		{name: "commit", ref: commit, content: "topic first\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src, err := layout.Resolve(url, tc.ref)
			if err != nil {
				t.Fatalf("Resolve(%q, %q): %v", url, tc.ref, err)
			}
			t.Cleanup(func() { _ = src.Cleanup() })

			if got := readFile(t, filepath.Join(src.Root(), "version.txt")); got != tc.content {
				t.Errorf("version.txt = %q, want %q", got, tc.content)
			}
			if got := strings.TrimSpace(runGit(t, src.Root(), "rev-parse", "--is-shallow-repository")); got != "true" {
				t.Errorf("is-shallow-repository = %q, want true", got)
			}
			if got := strings.TrimSpace(runGit(t, src.Root(), "rev-list", "--count", "HEAD")); got != "1" {
				t.Errorf("rev-list --count HEAD = %q, want 1 (history must not be fetched)", got)
			}
		})
	}
}

// TestResolveGitURLReportsMissingRef pins that a ref the remote does not
// advertise is reported as a bad --ref, not as a clone or transport failure.
func TestResolveGitURLReportsMissingRef(t *testing.T) {
	url, _, _, _ := layoutWithHistory(t)

	_, err := layout.Resolve(url, "no-such-ref")
	if err == nil {
		t.Fatal("Resolve accepted a ref missing from the remote")
	}
	if !strings.Contains(err.Error(), `--ref "no-such-ref" not found`) {
		t.Fatalf("Resolve error = %v, want a --ref not found error", err)
	}
}

// TestResolveGitURLExpandsAbbreviatedCommit pins the full-fetch fallback: a
// shallow fetch cannot serve an abbreviated commit id, so Resolve must fall
// back to fetching history and resolve the id locally.
func TestResolveGitURLExpandsAbbreviatedCommit(t *testing.T) {
	url, _, _, commit := layoutWithHistory(t)
	if len(commit) < 12 {
		t.Fatalf("commit %q is too short to abbreviate", commit)
	}

	src, err := layout.Resolve(url, commit[:8])
	if err != nil {
		t.Fatalf("Resolve(%q, %q): %v", url, commit[:8], err)
	}
	t.Cleanup(func() { _ = src.Cleanup() })

	if got := readFile(t, filepath.Join(src.Root(), "version.txt")); got != "topic first\n" {
		t.Errorf("version.txt = %q, want %q", got, "topic first\n")
	}
	if got := strings.TrimSpace(runGit(t, src.Root(), "rev-parse", "HEAD")); got != commit {
		t.Errorf("HEAD = %q, want %q", got, commit)
	}
}

// layoutWithHistory builds a repository with three commits, a tag on the root
// commit and a topic branch, and returns a file:// URL plus the refs. commit is
// the first commit on topic, i.e. not the tip of any branch.
func layoutWithHistory(t *testing.T) (url, branch, tag, commit string) {
	t.Helper()
	root := t.TempDir()
	runGit(t, root, "init", "--quiet")
	runGit(t, root, "config", "user.email", "layout@example.com")
	runGit(t, root, "config", "user.name", "layout")

	runGit(t, root, "checkout", "--quiet", "-b", "topic")
	writeFile(t, root, "root\n")
	runGit(t, root, "add", "--all")
	runGit(t, root, "commit", "--quiet", "-m", "root")
	runGit(t, root, "tag", "v1")

	writeFile(t, root, "topic first\n")
	runGit(t, root, "add", "--all")
	runGit(t, root, "commit", "--quiet", "-m", "topic first")
	commit = strings.TrimSpace(runGit(t, root, "rev-parse", "HEAD"))

	writeFile(t, root, "topic tip\n")
	runGit(t, root, "add", "--all")
	runGit(t, root, "commit", "--quiet", "-m", "topic tip")

	return "file://" + filepath.ToSlash(root), "topic", "v1", commit
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func writeFile(t *testing.T, root, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "version.txt"), []byte(content), 0o644); err != nil {
		t.Fatalf("write version.txt: %v", err)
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
