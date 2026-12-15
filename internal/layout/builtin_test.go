package layout

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestBuiltinArchiveMatchesLayout guards the embedded snapshot: layout/ is its
// own Go module and cannot be embedded directly, so builtin.tar.gz must be
// regenerated with `go generate ./internal/layout` whenever layout/ changes.
func TestBuiltinArchiveMatchesLayout(t *testing.T) {
	src := filepath.Join("..", "..", "layout")
	if _, err := os.Stat(src); err != nil {
		t.Skipf("layout/ source is not present in this checkout: %v", err)
	}
	want, err := snapshotTree(src)
	if err != nil {
		t.Fatalf("snapshot layout: %v", err)
	}
	source, err := ResolveBuiltin()
	if err != nil {
		t.Fatalf("resolve built-in layout: %v", err)
	}
	defer func() { _ = source.Cleanup() }()
	got, err := snapshotTree(source.Root())
	if err != nil {
		t.Fatalf("snapshot built-in layout: %v", err)
	}
	if len(got) != len(want) {
		t.Errorf("built-in layout has %d files, layout/ has %d; run `go generate ./internal/layout`", len(got), len(want))
	}
	for path, wantFile := range want {
		gotFile, ok := got[path]
		if !ok {
			t.Errorf("built-in layout is missing %s; run `go generate ./internal/layout`", path)
			continue
		}
		if gotFile.mode != wantFile.mode || gotFile.link != wantFile.link || !bytes.Equal(gotFile.data, wantFile.data) {
			t.Errorf("built-in layout entry %s differs from layout/; run `go generate ./internal/layout`", path)
		}
	}
	for path := range got {
		if _, ok := want[path]; !ok {
			t.Errorf("built-in layout has extra %s not in layout/; run `go generate ./internal/layout`", path)
		}
	}
}

type treeFile struct {
	mode os.FileMode
	link string
	data []byte
}

func snapshotTree(root string) (map[string]treeFile, error) {
	out := map[string]treeFile{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			switch d.Name() {
			case ".git", "_output", ".tmp":
				if rel != "." {
					return filepath.SkipDir
				}
			}
			return nil
		}
		switch d.Name() {
		case ".env", ".env.dev", ".env.prod":
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entry := treeFile{mode: info.Mode().Perm()}
		if info.Mode()&os.ModeSymlink != 0 {
			entry.link, err = os.Readlink(path)
			if err != nil {
				return err
			}
		} else {
			entry.data, err = os.ReadFile(path)
			if err != nil {
				return err
			}
		}
		out[rel] = entry
		return nil
	})
	return out, err
}

func TestBuiltinLayoutRecord(t *testing.T) {
	source, err := ResolveBuiltin()
	if err != nil {
		t.Fatalf("resolve built-in layout: %v", err)
	}
	defer func() { _ = source.Cleanup() }()
	if got := source.Describe(); got != "builtin" {
		t.Errorf("Describe = %q, want builtin", got)
	}
	project, err := Record(t.TempDir(), source)
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if project.Layout != "builtin" || project.Ref != "" || project.Commit != "" {
		t.Errorf("Record = %#v, want layout builtin with no ref/commit", project)
	}
}
