package blueprint

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

func TestValidateTracksDependsOnDeclared(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra string
		want  bool
	}{
		{name: "omitted means unknown", extra: "", want: false},
		{name: "explicit empty means declared none", extra: "depends_on = []\n", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			content := "schema = 1\npreset = \"minimal\"\n[[app]]\nname = \"svc\"\nlayer = \"service\"\nport = 9001\ncomponents = []\n" + tc.extra
			if err := os.WriteFile(filepath.Join(dir, "blueprint.toml"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err := Validate(Options{Catalog: &component.EmbeddedCatalog{}})
			if err != nil {
				t.Fatalf("Validate: %v", err)
			}
			defer func() { _ = res.Close() }()
			if len(res.Apps) != 1 || res.Apps[0].DependsOnDeclared != tc.want {
				t.Errorf("DependsOnDeclared = %v, want %v", res.Apps[0].DependsOnDeclared, tc.want)
			}
		})
	}
}
