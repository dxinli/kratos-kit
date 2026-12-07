package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewCopiesTrackedLocalLayout(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "newproj")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/newproj",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	assertFile(t, target, "go.mod", "module github.com/example/newproj\n\ngo 1.22\n")
	assertFile(t, target, "README.md", "# newproj\n\nThis project is a Kratos layout.\n")
	assertFile(t, target, "AGENTS.md", "Use `newproj` as the template.\n")
	assertFile(t, target, "Makefile", "MODULE := github.com/example/newproj\n")
	assertFile(t, target, "copy-me.txt", "copy me\n")
	assertFile(t, target, "tools/kratos-kit/templates/app.tmpl", "app template\n")

	for _, rel := range []string{
		"app/example/main.go",
		"api/example/v1/example.proto",
		"deploy/compose/services/example.yml",
		"pkg/thing.pb.go",
		"clients/packages/types/src/gen/index.ts",
		"docs/openapi/openapi.yaml",
		"_output/bin/app",
		".tmp/cache",
	} {
		assertMissing(t, target, rel)
	}

	for _, rel := range []string{"api", "app", "deploy/compose/services"} {
		assertEmptyDir(t, target, rel)
	}

	if !strings.Contains(stdout, "Layout: local") {
		t.Errorf("summary does not name the local layout source:\n%s", stdout)
	}
	assertContains(t, stdout, "Target: "+target)
	assertContains(t, stdout, "Name: newproj")
	assertContains(t, stdout, "Env prefix: NEWPROJ")
	assertContains(t, stdout, "Copied: 19 files")
	assertContains(t, stdout, "Empty directories: api, app, deploy/compose/services")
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
	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/fidelity",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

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

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
		"--name", "my-project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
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

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "Name: trailing-")
	assertContains(t, stdout, "Env prefix: TRAILING")
}

func TestNewUsesDirectoryBasenameAsDefaultName(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "my-dir")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "Name: my-dir")
	assertContains(t, stdout, "Env prefix: MY_DIR")
}
