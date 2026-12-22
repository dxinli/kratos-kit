package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallPostgresWritesDevInfrastructure(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("install: %v", err)
	}
	for rel, want := range map[string]string{
		"deploy/compose/dev/postgres.yml": "services:",
		"deploy/compose/dev/postgres.env": "POSTGRES_HOST_PORT=5433",
		"deploy/compose/dev/postgres.sh":  "KRATOS_DSN_HOOKS+=",
	} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("missing dev file %s: %v", rel, err)
			continue
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s lacks %q:\n%s", rel, want, data)
		}
	}

	// Idempotent reinstall keeps the dev files untouched and --check passes.
	before := mustRead(t, root, "deploy/compose/dev/postgres.yml")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")); err != nil {
		t.Fatalf("second install: %v", err)
	}
	if after := mustRead(t, root, "deploy/compose/dev/postgres.yml"); after != before {
		t.Errorf("reinstall changed dev compose file")
	}
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "postgres")
	opts.Check = true
	if err := Run(opts); err != nil {
		t.Fatalf("check after install: %v", err)
	}
}

func TestInstallDevInfrastructureDryRunCheckAndConflict(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	opts := installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")
	opts.DryRun = true
	var out strings.Builder
	opts.Stdout = &out
	if err := Run(opts); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !strings.Contains(out.String(), "write deploy/compose/dev/redis.yml") {
		t.Errorf("dry run plan lacks dev file:\n%s", out.String())
	}
	assertMissing(t, root, "deploy/compose/dev/redis.yml")

	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")); err != nil {
		t.Fatalf("install redis: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "deploy/compose/dev/redis.yml")); err != nil {
		t.Fatal(err)
	}
	check := installOptions(root, "fulfillment", &recordingRunner{t: t}, "redis")
	check.Check = true
	out.Reset()
	check.Stdout = &out
	if err := Run(check); err == nil {
		t.Fatalf("check passed with missing dev file")
	}
	if !strings.Contains(out.String(), "deploy/compose/dev/redis.yml") {
		t.Errorf("check output does not name the missing dev file:\n%s", out.String())
	}

	conflictRoot := newFixtureApp(t, "fulfillment")
	writeFixtureFile(t, conflictRoot, "deploy/compose/dev/redis.yml", "services: {}\n")
	err := Run(installOptions(conflictRoot, "fulfillment", &recordingRunner{t: t}, "redis"))
	if err == nil || !strings.Contains(err.Error(), "--adopt") {
		t.Fatalf("unregistered existing dev file error = %v, want --adopt hint", err)
	}
	adopt := installOptions(conflictRoot, "fulfillment", &recordingRunner{t: t}, "redis")
	adopt.Adopt = true
	if err := Run(adopt); err != nil {
		t.Fatalf("adopt with existing dev file: %v", err)
	}
	if got := mustRead(t, conflictRoot, "deploy/compose/dev/redis.yml"); got != "services: {}\n" {
		t.Errorf("adopt rewrote existing dev file:\n%s", got)
	}
}

func TestInstallDevInfrastructureRollsBack(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	runner := &recordingRunner{t: t, failAt: "wire"}
	if err := Run(installOptions(root, "fulfillment", runner, "postgres")); err == nil {
		t.Fatalf("install with failing wire succeeded")
	}
	for _, rel := range []string{
		"deploy/compose/dev/postgres.yml",
		"deploy/compose/dev/postgres.env",
		"deploy/compose/dev/postgres.sh",
	} {
		assertMissing(t, root, rel)
	}
}
