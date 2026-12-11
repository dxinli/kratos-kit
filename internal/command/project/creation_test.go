package project_test

import (
	"path/filepath"
	"testing"
)

func TestNewCreatesMissingTargetAndParents(t *testing.T) {
	layout := newTestLayout(t)
	target := filepath.Join(t.TempDir(), "nested", "project")

	mustRunNew(t, layout, target, "github.com/example/project")
	assertFile(t, target, "go.mod", "module github.com/example/project\n\ngo 1.22\n")
}

func TestNewAcceptsExplicitEnvPrefix(t *testing.T) {
	layout := newTestLayout(t)
	target := newTestTarget(t, "explicit")

	stdout, _ := mustRunNew(t, layout, target, "github.com/example/project",
		"--name", "my-app", "--env-prefix", "CUSTOM_PREFIX")
	assertContains(t, stdout, "Name: my-app")
	assertContains(t, stdout, "Env prefix: CUSTOM_PREFIX")
}
