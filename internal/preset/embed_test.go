package preset

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/dxinli/kratos-kit/internal/component"
)

func TestEmbeddedPresetDocTemplateContentLoaded(t *testing.T) {
	old := builtinFS
	t.Cleanup(func() { builtinFS = old })
	builtinFS = fstest.MapFS{
		"builtin/demo/preset.toml":    {Data: []byte("schema = 1\nname = \"demo\"\ndescription = \"Demo\"\ndoc_template = \"docs/arch.tmpl\"\n")},
		"builtin/demo/docs/arch.tmpl": {Data: []byte("# Embedded {{.ProjectName}}\n")},
	}
	res, err := Resolve("demo", "", &component.EmbeddedCatalog{})
	if err != nil {
		t.Fatalf("Resolve builtin preset with doc_template: %v", err)
	}
	defer func() { _ = res.Close() }()
	if res.DocTemplate != "docs/arch.tmpl" {
		t.Errorf("DocTemplate = %q, want docs/arch.tmpl", res.DocTemplate)
	}
	if got := string(res.DocTemplateContent); got != "# Embedded {{.ProjectName}}\n" {
		t.Errorf("DocTemplateContent = %q", got)
	}

	builtinFS = fstest.MapFS{
		"builtin/broken/preset.toml": {Data: []byte("schema = 1\nname = \"broken\"\ndescription = \"Broken\"\ndoc_template = \"missing.tmpl\"\n")},
	}
	if _, err := Resolve("broken", "", &component.EmbeddedCatalog{}); err == nil {
		t.Fatal("embedded preset with missing doc_template resolved")
	} else {
		pe, ok := err.(*Error)
		if !ok {
			t.Fatalf("error = %T %v, want *Error", err, err)
		}
		found := false
		for _, detail := range pe.Details {
			if detail.Path == "doc_template" && detail.Code == "invalid_doc_template" {
				found = true
			}
		}
		if !found {
			t.Errorf("error details = %+v, want invalid_doc_template", pe.Details)
		}
	}
}

func TestEmbeddedPresetDescriptionInheritanceFromFS(t *testing.T) {
	old := builtinFS
	t.Cleanup(func() { builtinFS = old })
	builtinFS = fstest.MapFS{
		"builtin/base/preset.toml":  {Data: []byte("schema = 1\nname = \"base\"\ndescription = \"Base\"\n")},
		"builtin/child/preset.toml": {Data: []byte("schema = 1\nname = \"child\"\nextends = \"base\"\n")},
	}
	res, err := Resolve("child", "", &component.EmbeddedCatalog{})
	if err != nil {
		t.Fatalf("Resolve child: %v", err)
	}
	defer func() { _ = res.Close() }()
	if res.Description != "Base" {
		t.Errorf("Description = %q, want inherited Base", res.Description)
	}
}

func TestLocalPresetDocTemplateContentLoaded(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "preset.toml"), []byte("schema = 1\nname = \"local\"\ndescription = \"Local\"\ndoc_template = \"arch.tmpl\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "arch.tmpl"), []byte("local template\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Resolve(dir, "", &component.EmbeddedCatalog{})
	if err != nil {
		t.Fatalf("Resolve local: %v", err)
	}
	defer func() { _ = res.Close() }()
	if string(res.DocTemplateContent) != "local template\n" {
		t.Errorf("DocTemplateContent = %q", res.DocTemplateContent)
	}
}
