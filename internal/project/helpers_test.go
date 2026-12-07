package project_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/project"
)

// run executes the new command directly, mirroring the root's error handling:
// errors become exit code 1 and a single "Error:" line on stderr.
func run(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := project.NewCommand(&out, &errOut)
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors = true
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(&errOut, "Error: %v\n", err)
		code = 1
	}
	return out.String(), errOut.String(), code
}

// mustRunNew executes `new` with the required flags plus extra, and fails the
// test unless it succeeds. It returns the captured stdout and stderr.
func mustRunNew(t *testing.T, layout, target, module string, extra ...string) (stdout, stderr string) {
	t.Helper()
	args := []string{target, "--layout", layout, "--module", module}
	args = append(args, extra...)
	stdout, stderr, code := run(t, args...)
	if code != 0 {
		t.Fatalf("new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	return stdout, stderr
}

// newTestLayout copies the testdata fixture into a temporary directory, adds
// files whose git metadata cannot live comfortably in testdata (binary, CRLF,
// executable, symlink), then initializes and commits it as a git work tree.
func newTestLayout(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "layout")
	copyTree(t, filepath.Join("testdata", "layout"), root)

	writeFile(t, filepath.Join(root, "scripts", "build.sh"), "#!/bin/sh\necho build\n")
	if err := os.Chmod(filepath.Join(root, "scripts", "build.sh"), 0o755); err != nil {
		t.Fatalf("chmod build.sh: %v", err)
	}
	writeFile(t, filepath.Join(root, "assets", "logo.bin"), string([]byte{0x89, 'P', 'N', 'G', 0x00, 0x01, 0x02}))
	writeFile(t, filepath.Join(root, "crlf.txt"), "# layout\r\nThis project is a Kratos layout.\r\n")
	if err := os.Symlink("README.md", filepath.Join(root, "README.link")); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "fixture@example.com")
	runGit(t, root, "config", "user.name", "Fixture")
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-q", "-m", "fixture")
	return root
}

func newTestTarget(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join(t.TempDir(), name)
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func copyTree(t *testing.T, src, dst string) {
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

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func assertFile(t *testing.T, root, rel, want string) {
	t.Helper()
	got := mustRead(t, filepath.Join(root, filepath.FromSlash(rel)))
	if got != want {
		t.Errorf("%s content = %q, want %q", rel, got, want)
	}
}

func assertMissing(t *testing.T, root, rel string) {
	t.Helper()
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	if err == nil {
		t.Errorf("%s exists, want it absent", rel)
	} else if !os.IsNotExist(err) {
		t.Errorf("stat %s: %v", rel, err)
	}
}

func assertEmptyDir(t *testing.T, root, rel string) {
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

func assertContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("output does not contain %q:\n%s", needle, haystack)
	}
}
