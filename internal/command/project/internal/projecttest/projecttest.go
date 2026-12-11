// Package projecttest holds filesystem and git fixtures shared by the
// project new and project init tests. It stays private to the project command
// subtree and never imports the commands themselves.
package projecttest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// WriteFile creates the parent directories and writes content.
func WriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// MustRead returns the file content or fails the test.
func MustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// RunGit runs git in dir and returns trimmed combined output.
func RunGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// NewTestProjectRoot creates a temporary project with a go.mod and changes
// the working directory to its root.
func NewTestProjectRoot(t *testing.T, module string) string {
	t.Helper()
	root := t.TempDir()
	WriteFile(t, filepath.Join(root, "go.mod"), "module "+module+"\n\ngo 1.27.4\n")
	t.Chdir(root)
	return root
}

// NewLayout copies the layout fixture into a temporary directory, adds files
// whose git metadata cannot live comfortably in testdata (binary, CRLF,
// executable, symlink), then initializes and commits it as a git work tree.
func NewLayout(t *testing.T, fixture string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "layout")
	CopyTree(t, fixture, root)

	WriteFile(t, filepath.Join(root, "scripts", "build.sh"), "#!/bin/sh\necho build\n")
	if err := os.Chmod(filepath.Join(root, "scripts", "build.sh"), 0o755); err != nil {
		t.Fatalf("chmod build.sh: %v", err)
	}
	WriteFile(t, filepath.Join(root, "assets", "logo.bin"), string([]byte{0x89, 'P', 'N', 'G', 0x00, 0x01, 0x02}))
	WriteFile(t, filepath.Join(root, "crlf.txt"), "# layout\r\nThis project is a Kratos layout.\r\n")
	if err := os.Symlink("README.md", filepath.Join(root, "README.link")); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	RunGit(t, root, "init", "-q")
	RunGit(t, root, "config", "user.email", "fixture@example.com")
	RunGit(t, root, "config", "user.name", "Fixture")
	RunGit(t, root, "add", "-A")
	RunGit(t, root, "commit", "-q", "-m", "fixture")
	return root
}

// NewTarget returns a path under the test's temporary directory.
func NewTarget(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join(t.TempDir(), name)
}

// CopyTree copies a directory tree, preserving mode and symlinks.
func CopyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatalf("copy fixture %s: %v", src, err)
	}
}

// AssertFile asserts that rel under root has want as its exact content.
func AssertFile(t *testing.T, root, rel, want string) {
	t.Helper()
	got := MustRead(t, filepath.Join(root, filepath.FromSlash(rel)))
	if got != want {
		t.Errorf("%s content = %q, want %q", rel, got, want)
	}
}

// AssertMissing asserts that rel under root does not exist.
func AssertMissing(t *testing.T, root, rel string) {
	t.Helper()
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	if err == nil {
		t.Errorf("%s exists, want it absent", rel)
	} else if !os.IsNotExist(err) {
		t.Errorf("stat %s: %v", rel, err)
	}
}

// AssertEmptyDir asserts that rel under root is an empty directory.
func AssertEmptyDir(t *testing.T, root, rel string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read dir %s: %v", rel, err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("%s is not empty: %s", rel, strings.Join(names, ", "))
	}
}

// AssertContains asserts that haystack contains needle.
func AssertContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("output does not contain %q:\n%s", needle, haystack)
	}
}
