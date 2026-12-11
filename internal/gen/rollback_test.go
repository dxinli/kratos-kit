package gen

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/meta"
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

// TestGenApiFailureRemovesCreatedFiles proves a failing gen api run leaves no
// new file behind: the CRUD proto and the generated chain are removed and the
// snapshotted files are restored.
func TestGenApiFailureRemovesCreatedFiles(t *testing.T) {
	root := newAPIServiceProject(t)
	rec, err := meta.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	app := rec.AppByName("fulfillment")
	if app == nil {
		t.Fatal("fixture app missing")
	}
	crudProto := filepath.Join(root, "api", "fulfillment", "v1", "store.proto")
	if _, err := os.Stat(crudProto); err == nil {
		t.Fatalf("fixture already has %s", crudProto)
	}
	before := projectSnapshot(t, root)

	err = RunAPI(apiRunOptions{
		ProjectRoot: root,
		App:         *app,
		Module:      genModule,
		Runner:      &fakeRunner{t: t, failAt: "wire"},
		Stdout:      io.Discard,
		Stderr:      io.Discard,
		All:         true,
	})
	if err == nil {
		t.Fatal("gen api with a failing wire step succeeded, want failure")
	}
	if after := projectSnapshot(t, root); before != after {
		t.Errorf("failed gen api left the tree changed:\n--before--\n%s\n--after--\n%s", before, after)
	}
	if _, err := os.Stat(crudProto); err == nil {
		t.Errorf("failed gen api left the generated CRUD proto %s behind", crudProto)
	}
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
