package new_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewCopiesTrackedLocalLayout(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "newproj")

	stdout, stderr := mustRunNew(t, layout, target, "github.com/example/newproj")

	assertFile(t, target, "go.mod", "module github.com/example/newproj\n\ngo 1.22\n")
	readme := mustRead(t, filepath.Join(target, "README.md"))
	assertContains(t, readme, "<!-- kratos-kit 生成文档：创建后归项目所有，可自由编辑；仅显式 `kratos-kit docs render --force` 会重新渲染。 -->\n")
	assertContains(t, readme, "# newproj\n")
	assertContains(t, readme, "github.com/example/newproj")
	agents := mustRead(t, filepath.Join(target, "AGENTS.md"))
	assertContains(t, agents, "# AGENTS.md")
	assertContains(t, agents, "docs/agents/rules/adr.md")
	for _, rel := range []string{
		"CLAUDE.md", "GLOSSARY.md",
		"docs/spec/architecture.md", "docs/spec/project-management.md", "docs/spec/README.md",
		"docs/agents/rules/README.md", "docs/agents/rules/coding.md", "docs/agents/rules/engineering.md", "docs/agents/rules/adr.md",
		"docs/adr/README.md", "docs/adr/_template.md",
	} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(rel))); err != nil {
			t.Errorf("legacy project new lacks rendered doc %s: %v", rel, err)
		}
	}
	assertFile(t, target, "Makefile", "MODULE := github.com/example/newproj\n")
	assertFile(t, target, "copy-me.txt", "copy me\n")
	assertFile(t, target, "tools/keep.txt", "keep tool\n")
	assertFile(t, target, "tools/kratos-kit/notes.txt", "kit notes\n")
	assertFile(t, target, "app/README.md", appReadme)
	assertFile(t, target, "api/README.md", apiReadme)

	for _, rel := range []string{
		"app/example/main.go",
		"api/example/v1/example.proto",
		"deploy/compose/services/example.yml",
		"tools/kratos-kit/templates/app.tmpl",
		"pkg/thing.pb.go",
		"clients/packages/types/src/gen/index.ts",
		"docs/openapi/openapi.yaml",
		"_output/bin/app",
		".tmp/cache",
	} {
		assertMissing(t, target, rel)
	}

	assertEmptyDir(t, target, "deploy/compose/services")

	if !strings.Contains(stdout, "Layout: local") {
		t.Errorf("summary does not name the local layout source:\n%s", stdout)
	}
	assertContains(t, stdout, "Target: "+target)
	assertContains(t, stdout, "Name: newproj")
	assertContains(t, stdout, "Env prefix: NEWPROJ")
	assertContains(t, stdout, "Copied: 22 files")
	assertContains(t, stdout, "Empty directories: deploy/compose/services")
	assertContains(t, stdout, "cd "+target)
	assertContains(t, stdout, "make setup")
	assertContains(t, stdout, "make gen")
	if stderr != "" {
		t.Errorf("unexpected stderr:\n%s", stderr)
	}
}

func TestNewPreservesFileFidelity(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "fidelity")
	mustRunNew(t, layout, target, "github.com/example/fidelity")

	info, err := os.Stat(filepath.Join(target, "scripts", "build.sh"))
	if err != nil {
		t.Fatalf("stat executable: %v", err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Errorf("scripts/build.sh mode = %o, want executable bit set", info.Mode().Perm())
	}

	link, err := os.Readlink(filepath.Join(target, "README.link"))
	if err != nil {
		t.Fatalf("read symlink: %v", err)
	}
	if link != "README.md" {
		t.Errorf("symlink target = %q, want README.md", link)
	}

	if got := mustRead(t, filepath.Join(target, "assets", "logo.bin")); got != string([]byte{0x89, 'P', 'N', 'G', 0x00, 0x01, 0x02}) {
		t.Errorf("binary content was altered: %q", got)
	}
	if got := mustRead(t, filepath.Join(target, "crlf.txt")); got != "# fidelity\r\nThis project is a Kratos layout.\r\n" {
		t.Errorf("CRLF content was altered: %q", got)
	}
}

func TestNewNameAndEnvPrefixDefaults(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "dir-name")

	stdout, _ := mustRunNew(t, layout, target, "github.com/example/project", "--name", "my-project")
	assertContains(t, stdout, "Name: my-project")
	assertContains(t, stdout, "Env prefix: MY_PROJECT")
}

// TestNewDerivesValidEnvPrefixFromTrailingHyphen covers a valid project name
// whose default env prefix would otherwise end in "_", which the validator
// rejects. An explicit --env-prefix with a trailing "_" still fails; see
// TestNewRejectsInvalidFlagValuesBeforeWriting.
func TestNewDerivesValidEnvPrefixFromTrailingHyphen(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "trailing-")

	stdout, _ := mustRunNew(t, layout, target, "github.com/example/project")
	assertContains(t, stdout, "Name: trailing-")
	assertContains(t, stdout, "Env prefix: TRAILING")
}

func TestNewUsesDirectoryBasenameAsDefaultName(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "my-dir")

	stdout, _ := mustRunNew(t, layout, target, "github.com/example/project")
	assertContains(t, stdout, "Name: my-dir")
	assertContains(t, stdout, "Env prefix: MY_DIR")
}
