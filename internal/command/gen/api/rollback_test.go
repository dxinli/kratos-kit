package api

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/meta"
)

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

// TestGenApiBuildFailureRollsBack proves the final build step is part of the
// rollback contract: the buf/wire artifacts the run rewrote are restored, the
// generated CRUD proto is removed, and the tree matches its pre-run state.
func TestGenApiBuildFailureRollsBack(t *testing.T) {
	root := newAPIServiceProject(t)
	rec, err := meta.ReadFile(filepath.Join(root, "kratos-kit.toml"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	app := rec.AppByName("fulfillment")
	if app == nil {
		t.Fatal("fixture app missing")
	}
	before := projectSnapshot(t, root)

	err = RunAPI(apiRunOptions{
		ProjectRoot: root,
		App:         *app,
		Module:      genModule,
		Runner:      &fakeRunner{t: t, failAt: "build", writeArtifacts: true},
		Stdout:      io.Discard,
		Stderr:      io.Discard,
		All:         true,
	})
	if err == nil {
		t.Fatal("gen api with a failing build step succeeded, want failure")
	}
	if after := projectSnapshot(t, root); before != after {
		t.Errorf("failed build left the tree changed:\n--before--\n%s\n--after--\n%s", before, after)
	}
}
