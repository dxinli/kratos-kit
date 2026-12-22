package new

import (
	"bytes"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/dxinli/kratos-kit/internal/meta"
)

// TestRunUsesExplicitProjectRoot proves the reusable Run entry does not depend
// on the working directory: project root, name, layer, port and image prefix
// are all explicit inputs shared with project new orchestration.
func TestRunUsesExplicitProjectRoot(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module github.com/example/orchestrated\n\ngo 1.27.4\n")
	writeFile(t, root, "kratos-kit.toml", "schema = 1\n\n[project]\nname = \"orchestrated\"\n")
	other := t.TempDir()
	t.Chdir(other)

	fake := &fakeToolRunner{t: t, writeArtifacts: true}
	var stdout, stderr bytes.Buffer
	err := Run(RunOptions{
		ProjectRoot: root,
		Name:        "orders",
		Layer:       layerAdmin,
		Port:        9100,
		ImagePrefix: "custom",
		Runner:      fake,
		Stdout:      &stdout,
		Err:         &stderr,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("unexpected stderr:\n%s", stderr.String())
	}
	if got := mustRead(t, filepath.Join(root, "app", "admin", "orders", "configs", "config.yaml")); !bytes.Contains([]byte(got), []byte("0.0.0.0:9100")) {
		t.Errorf("config.yaml does not carry explicit port:\n%s", got)
	}
	compose := mustRead(t, filepath.Join(root, "deploy", "compose", "services", "orders.yml"))
	if !bytes.Contains([]byte(compose), []byte("image: custom/orders:dev")) {
		t.Errorf("compose does not carry explicit image prefix:\n%s", compose)
	}
	wantSteps := []string{"preflight", "conf", "api", "tidy", "wire"}
	if !reflect.DeepEqual(fake.steps, wantSteps) {
		t.Errorf("runner steps = %v, want %v", fake.steps, wantSteps)
	}
	wantReq := map[string]string{
		"ProjectRoot": root,
		"AppDir":      "app/admin/orders",
		"ConfPath":    "app/admin/orders/internal/conf",
		"APIPath":     "api/orders/v1",
	}
	req := fake.requests[0]
	if req.ProjectRoot != wantReq["ProjectRoot"] || req.AppDir != wantReq["AppDir"] || req.ConfPath != wantReq["ConfPath"] || req.APIPath != wantReq["APIPath"] {
		t.Errorf("request = %#v, want %v", req, wantReq)
	}
	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	app := rec.AppByName("orders")
	if app == nil || app.Layer != layerAdmin || app.Port != 9100 || app.Image != "custom/orders" {
		t.Errorf("metadata app = %+v, want admin port 9100 image custom/orders", app)
	}
	if _, err := filepath.Glob(filepath.Join(root, "app", "admin", "orders", "cmd", "wire_gen.go")); err != nil {
		t.Fatalf("glob wire artifact: %v", err)
	}
}
