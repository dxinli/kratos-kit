package new_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewUsesBuiltinLayoutByDefault(t *testing.T) {
	target := newTestTarget(t, "builtin-project")

	stdout, stderr, code := run(t, target, "--module", "github.com/example/builtin-project")
	if code != 0 {
		t.Fatalf("project new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "Layout: builtin")
	if stderr != "" {
		t.Errorf("unexpected stderr:\n%s", stderr)
	}

	metaPath := filepath.Join(target, "kratos-kit.toml")
	meta := mustRead(t, metaPath)
	for _, want := range []string{
		`name = "builtin-project"`,
		`layout = "builtin"`,
	} {
		if !strings.Contains(meta, want) {
			t.Errorf("metadata lacks %q:\n%s", want, meta)
		}
	}
	if strings.Contains(meta, "ref =") || strings.Contains(meta, "commit =") {
		t.Errorf("built-in layout recorded ref/commit:\n%s", meta)
	}

	goMod := mustRead(t, filepath.Join(target, "go.mod"))
	if !strings.Contains(goMod, "module github.com/example/builtin-project") {
		t.Errorf("go.mod was not rewritten to the target module:\n%s", goMod)
	}
	if strings.Contains(goMod, "github.com/dxinli/layout") {
		t.Errorf("go.mod still carries the source layout module:\n%s", goMod)
	}
	for _, rel := range []string{"Makefile", "buf.yaml", "AGENTS.md", "script/make-rules/gen.mk"} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(rel))); err != nil {
			t.Errorf("built-in skeleton lacks %s: %v", rel, err)
		}
	}
	for _, rel := range []string{"api", "app", "deploy/compose/services"} {
		assertEmptyDir(t, target, rel)
	}
	assertMissing(t, target, "app/service/fulfillment/cmd/main.go")
}
