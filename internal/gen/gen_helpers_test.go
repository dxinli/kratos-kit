package gen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// genWriteFile writes a fixture file, creating parent directories.
func genWriteFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// genReadFile reads one file relative to a project root.
func genReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// genFileSnapshot renders several files as "rel=content" lines for drift
// assertions.
func genFileSnapshot(t *testing.T, root string, rels ...string) string {
	t.Helper()
	var b strings.Builder
	for _, rel := range rels {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		b.WriteString(rel + "=" + string(data) + "\n")
	}
	return b.String()
}

// genTreeSnapshot walks the project root and renders every file as
// "rel=content", so two snapshots can be diffed for idempotency.
func genTreeSnapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (!strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, ".sql")) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		b.WriteString(filepath.ToSlash(rel) + "=" + string(data) + "\n")
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return b.String()
}

// diffTrees renders the changed lines between two snapshots.
func diffTrees(t *testing.T, before, after string) string {
	t.Helper()
	var b strings.Builder
	beforeLines := strings.Split(before, "\n")
	afterLines := strings.Split(after, "\n")
	for _, line := range afterLines {
		if !containsStr(beforeLines, line) && line != "" {
			b.WriteString("+ " + line + "\n")
		}
	}
	for _, line := range beforeLines {
		if !containsStr(afterLines, line) && line != "" {
			b.WriteString("- " + line + "\n")
		}
	}
	return b.String()
}

func containsStr(lines []string, line string) bool {
	for _, l := range lines {
		if l == line {
			return true
		}
	}
	return false
}
