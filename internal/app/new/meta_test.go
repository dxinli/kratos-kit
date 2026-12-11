package new

import (
	"testing"

	"github.com/dxinli/kratos-kit/internal/meta"
)

// TestRegisterAppIsIdempotent pins the append/update semantics of the registry
// write: adding the same app again updates the entry instead of duplicating
// it, so later commands re-registering an app stay consistent.
func TestRegisterAppIsIdempotent(t *testing.T) {
	rec := registerApp(meta.Record{Schema: 1, Project: meta.Project{Name: "x"}}, meta.App{
		Name: "demo", Layer: layerService, Port: 9000, Image: "x/demo",
	})
	if len(rec.Apps) != 1 {
		t.Fatalf("first register added %d apps, want 1", len(rec.Apps))
	}

	rec = registerApp(rec, meta.App{Name: "demo", Layer: layerService, Port: 9100, Image: "x/demo"})
	if len(rec.Apps) != 1 {
		t.Fatalf("re-register duplicated the app: %#v", rec.Apps)
	}
	if rec.Apps[0].Port != 9100 {
		t.Errorf("port = %d, want 9100", rec.Apps[0].Port)
	}
}
