package cli

import (
	"path/filepath"
	"testing"
)

func TestNewCreatesMissingTargetAndParents(t *testing.T) {
	layout := newTestLayout(t)
	target := filepath.Join(t.TempDir(), "nested", "project")

	_, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertFile(t, target, "go.mod", "module github.com/example/project\n\ngo 1.22\n")
}

func TestNewAcceptsExplicitEnvPrefix(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "explicit")

	stdout, stderr, code := run(t,
		"new", target,
		"--layout", layout,
		"--module", "github.com/example/project",
		"--name", "my-app",
		"--env-prefix", "CUSTOM_PREFIX",
	)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	assertContains(t, stdout, "Name: my-app")
	assertContains(t, stdout, "Env prefix: CUSTOM_PREFIX")
}
