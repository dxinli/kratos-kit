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

func TestValidateDataOwnershipSubjectUniqueness(t *testing.T) {
	cases := []struct {
		name       string
		content    string
		wantCode   string
		wantPath   string
		wantDetail bool
	}{
		{
			name: "same app may reference its structured subject",
			content: `schema = 1
preset = "minimal"
[[app]]
name = "a"
layer = "service"
port = 9001
components = []
data_ownership = ["a.stores"]
[[data_ownership]]
subject = "a.stores"
owner = "a"
`,
			wantDetail: true,
		},
		{
			name: "two apps cannot claim the same subject",
			content: `schema = 1
preset = "minimal"
[[app]]
name = "a"
layer = "service"
port = 9001
components = []
data_ownership = ["shared.stores"]
[[app]]
name = "b"
layer = "service"
port = 9002
components = []
data_ownership = ["shared.stores"]
`,
			wantCode: "duplicate_name",
			wantPath: "app[1].data_ownership[0]",
		},
		{
			name: "app cannot claim a subject owned by another app",
			content: `schema = 1
preset = "minimal"
[[app]]
name = "a"
layer = "service"
port = 9001
components = []
[[app]]
name = "b"
layer = "service"
port = 9002
components = []
data_ownership = ["a.stores"]
[[data_ownership]]
subject = "a.stores"
owner = "a"
`,
			wantCode: "duplicate_name",
			wantPath: "app[1].data_ownership[0]",
		},
		{
			name: "top-level subjects must be unique",
			content: `schema = 1
preset = "minimal"
[[app]]
name = "a"
layer = "service"
port = 9001
components = []
[[data_ownership]]
subject = "a.stores"
owner = "a"
[[data_ownership]]
subject = "a.stores"
owner = "a"
`,
			wantCode: "duplicate_name",
			wantPath: "data_ownership[1].subject",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			if err := os.WriteFile(filepath.Join(dir, "blueprint.toml"), []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err := Validate(Options{Catalog: &component.EmbeddedCatalog{}})
			if tc.wantDetail {
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
				_ = res.Close()
				return
			}
			failure, ok := err.(*Failure)
			if !ok {
				t.Fatalf("Validate error = %T %v, want *Failure", err, err)
			}
			found := false
			for _, entry := range failure.Errors {
				if entry.Code == tc.wantCode && entry.Path == tc.wantPath {
					found = true
				}
			}
			if !found {
				t.Errorf("errors = %+v, want %s at %s", failure.Errors, tc.wantCode, tc.wantPath)
			}
		})
	}
}

func TestValidatePresetAppsTrackDependsOnDeclared(t *testing.T) {
	cases := []struct {
		name string
		app  string
		want bool
	}{
		{name: "omitted means unknown", app: "", want: false},
		{name: "explicit empty means declared none", app: "depends_on = []\n", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			presetDir := filepath.Join(dir, "preset")
			if err := os.MkdirAll(presetDir, 0o755); err != nil {
				t.Fatal(err)
			}
			presetTOML := "schema = 1\nname = \"p\"\ndescription = \"P\"\n[[apps]]\nname = \"svc\"\nlayer = \"service\"\nport = 9001\ncomponents = []\n" + tc.app
			if err := os.WriteFile(filepath.Join(presetDir, "preset.toml"), []byte(presetTOML), 0o644); err != nil {
				t.Fatal(err)
			}
			blueprintTOML := "schema = 1\npreset = \"./preset\"\n"
			if err := os.WriteFile(filepath.Join(dir, "blueprint.toml"), []byte(blueprintTOML), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err := Validate(Options{Catalog: &component.EmbeddedCatalog{}})
			if err != nil {
				t.Fatalf("Validate: %v", err)
			}
			defer func() { _ = res.Close() }()
			if len(res.Apps) != 1 || res.Apps[0].DependsOnDeclared != tc.want {
				t.Errorf("preset app DependsOnDeclared = %v, want %v", res.Apps, tc.want)
			}
		})
	}
}

func TestValidateSlugADRReferenceIsExact(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll(filepath.Join(dir, "docs", "adr"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "adr", "0001-custom-extra.md"), []byte("# ADR\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	content := "schema = 1\npreset = \"minimal\"\n[[app]]\nname = \"svc\"\nlayer = \"service\"\nport = 9001\ncomponents = []\nadrs = [\"0001-custom\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "blueprint.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Validate(Options{Catalog: &component.EmbeddedCatalog{}})
	failure, ok := err.(*Failure)
	if !ok {
		t.Fatalf("Validate error = %T %v, want *Failure", err, err)
	}
	found := false
	for _, entry := range failure.Errors {
		if entry.Code == "dangling_reference" && entry.Path == "app[0].adrs[0]" {
			found = true
		}
	}
	if !found {
		t.Errorf("errors = %+v, want dangling_reference for slug ref", failure.Errors)
	}
}
