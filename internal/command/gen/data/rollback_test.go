package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// projectSnapshot renders every file of a project as "path=content" lines,
// including protos and generated artifacts, so rollback tests compare the
// whole tree.
func projectSnapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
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
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return b.String()
}

// TestGenDataTableFailureRollsBack proves a failing table-mode run restores
// the snapshot spanning both phases and deletes the files it created.
func TestGenDataTableFailureRollsBack(t *testing.T) {
	root := genFixtureApp(t)
	before := projectSnapshot(t, root)
	_, _, code := runGenWith(t, &genFakeRunner{t: t, failAt: "wire"}, root, "data", "fulfillment", "--all")
	if code == 0 {
		t.Fatal("gen data with a failing wire step succeeded, want failure")
	}
	if after := projectSnapshot(t, root); before != after {
		t.Errorf("failed gen data left the tree changed:\n%s", diffTrees(t, before, after))
	}
}

// TestGenDataDownstreamFailureRollsBack proves a failing downstream run
// restores snapshots and deletes the adapter/biz/config files it created.
func TestGenDataDownstreamFailureRollsBack(t *testing.T) {
	root := newDownstreamProject(t)
	before := projectSnapshot(t, root)
	_, _, code := runGenWith(t, &fakeRunner{t: t, failAt: "wire"}, root, "data", "staff", "--downstream", "fulfillment.StoreService")
	if code == 0 {
		t.Fatal("gen data --downstream with a failing wire step succeeded, want failure")
	}
	if after := projectSnapshot(t, root); before != after {
		t.Errorf("failed gen data --downstream left the tree changed:\n--before--\n%s\n--after--\n%s", before, after)
	}
}

// TestGenDataBuildFailureRollsBack proves the final build step is part of the
// rollback contract in both modes: a failed compile restores the snapshot and
// removes every created file.
func TestGenDataBuildFailureRollsBack(t *testing.T) {
	t.Run("table", func(t *testing.T) {
		root := genFixtureApp(t)
		before := projectSnapshot(t, root)
		_, _, code := runGenWith(t, &genFakeRunner{t: t, failAt: "build"}, root, "data", "fulfillment", "--all")
		if code == 0 {
			t.Fatal("gen data with a failing build step succeeded, want failure")
		}
		if after := projectSnapshot(t, root); before != after {
			t.Errorf("failed build left the tree changed:\n%s", diffTrees(t, before, after))
		}
	})

	t.Run("downstream", func(t *testing.T) {
		root := newDownstreamProject(t)
		before := projectSnapshot(t, root)
		_, _, code := runGenWith(t, &fakeRunner{t: t, failAt: "build"}, root, "data", "staff", "--downstream", "fulfillment.StoreService")
		if code == 0 {
			t.Fatal("gen data --downstream with a failing build step succeeded, want failure")
		}
		if after := projectSnapshot(t, root); before != after {
			t.Errorf("failed build left the tree changed:\n--before--\n%s\n--after--\n%s", before, after)
		}
	})
}
