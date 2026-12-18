package install

import (
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component/componenttest"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// TestInstallAppLifecycleSeams installs a component whose seams target
// app-params and app-servers, proving the generic seam renderer inserts into
// newApp's parameter list and kratos.Server(...) call, stays idempotent, and
// that MissingSeams follows the rendered fragments.
func TestInstallAppLifecycleSeams(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	catalog := componenttest.AppLifecycleCatalog(t)
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "mqtest")
	opts.Catalog = catalog
	if err := Run(opts); err != nil {
		t.Fatalf("install mqtest: %v", err)
	}

	mainPath := "app/service/fulfillment/cmd/main.go"
	main := mustRead(t, root, mainPath)
	for _, want := range []string{
		"func newApp(\n\tlogger *slog.Logger,\n\tgs *kgrpc.Server,\n\t_ *data.Data,\n\t// kratos-kit:app-params\n\tmqConsumer *data.MQConsumer,\n) *kratos.App {",
		"kratos.Server(\n\t\t\tgs,\n\t\t\t// kratos-kit:app-servers\n\t\t\tmqConsumer,\n\t\t),",
	} {
		if !strings.Contains(main, want) {
			t.Errorf("main.go lacks %q:\n%s", want, main)
		}
	}

	// A second run is a no-op and leaves the tree byte-identical.
	before := treeSnapshot(t, root)
	runner := &recordingRunner{t: t}
	opts = installOptions(root, "fulfillment", runner, "mqtest")
	opts.Catalog = catalog
	if err := Run(opts); err != nil {
		t.Fatalf("reinstall mqtest: %v", err)
	}
	if after := treeSnapshot(t, root); before != after {
		t.Errorf("reinstall changed the tree:\n%s\n--\n%s", before, after)
	}
	if len(runner.steps) != 0 {
		t.Errorf("reinstall ran tool steps though nothing changed: %v", runner.steps)
	}

	rec, err := meta.Load(meta.ProjectRoot(root))
	if err != nil {
		t.Fatalf("load metadata: %v", err)
	}
	app := rec.AppByName("fulfillment")
	if app == nil {
		t.Fatal("metadata has no fulfillment app")
	}
	manifest, err := catalog.Manifest("mqtest")
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	missing, err := MissingSeams(root, *app, manifest, catalog)
	if err != nil {
		t.Fatalf("check seams after install: %v", err)
	}
	if len(missing) != 0 {
		t.Errorf("missing seams after install = %v, want none", missing)
	}

	// Deleting a fragment line while leaving the marker in place is drift.
	for _, tc := range []struct {
		name   string
		needle string
		marker string
	}{
		{name: "app-params", needle: "mqConsumer *data.MQConsumer,", marker: "kratos-kit:app-params"},
		{name: "app-servers", needle: "\tmqConsumer,", marker: "kratos-kit:app-servers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edited := componenttest.RemoveLine(t, main, tc.needle)
			writeFixtureFile(t, root, mainPath, edited)
			missing, err := MissingSeams(root, *app, manifest, catalog)
			if err != nil {
				t.Fatalf("check seams: %v", err)
			}
			if len(missing) != 1 || !strings.Contains(missing[0], tc.marker) {
				t.Errorf("missing seams = %v, want one reporting %s", missing, tc.marker)
			}
		})
	}
}
