package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/meta"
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

func TestInstallSQLCWritesGenHook(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc")); err != nil {
		t.Fatalf("install sqlc: %v", err)
	}
	for rel, want := range map[string]string{
		"script/gen.d/sqlc.sh":     "tool sqlc generate",
		"script/gen.d/nonexistent": "",
	} {
		if want == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("missing gen hook %s: %v", rel, err)
			continue
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s lacks %q:\n%s", rel, want, data)
		}
	}
}

func TestInstallClientContractWritesProjectContributions(t *testing.T) {
	root := newFixtureInterfaceApp(t, "staff")
	if err := Run(installOptions(root, "staff", &recordingRunner{t: t}, "client-contract")); err != nil {
		t.Fatalf("install client-contract: %v", err)
	}
	for rel, want := range map[string]string{
		"buf.gen.client.yaml":                   "title=fixture-api",
		"clients/packages/types/package.json":   `"name": "@fixture/types"`,
		"clients/packages/types/pnpm-lock.yaml": "lockfileVersion: '9.0'",
		"clients/packages/types/.gitignore":     "node_modules/",
		"script/gen.d/client-contract.sh":       "buf generate --template buf.gen.client.yaml",
		"script/setup.d/client-contract.sh":     "pnpm --dir",
		"mise.toml":                             "protoc-gen-openapi",
		"kratos-kit.toml":                       `name = "client-contract"`,
	} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("missing client-contract output %s: %v", rel, err)
			continue
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s lacks %q:\n%s", rel, want, data)
		}
	}

	// A second interface app installing the same shared component records the
	// component in its metadata even though project files already match.
	rec, err := readMetaForTest(root)
	if err != nil {
		t.Fatal(err)
	}
	rec.Apps = append(rec.Apps, rec.Apps[0])
	rec.Apps[len(rec.Apps)-1].Name = "staff2"
	rec.Apps[len(rec.Apps)-1].Components = nil
	writeMetaForTest(t, root, rec)
	if err := os.MkdirAll(filepath.Join(root, "app", "interface", "staff2"), 0o755); err != nil {
		t.Fatal(err)
	}
	second := installOptions(root, "staff2", &recordingRunner{t: t}, "client-contract")
	if err := Run(second); err != nil {
		t.Fatalf("install client-contract into second app: %v", err)
	}
	recorded := mustRead(t, root, "kratos-kit.toml")
	if strings.Count(recorded, `name = "client-contract"`) != 2 {
		t.Errorf("second app did not record client-contract:\n%s", recorded)
	}

	// Missing project file is drift and dry-run/check never writes.
	opts := installOptions(root, "staff", &recordingRunner{t: t}, "client-contract")
	opts.Check = true
	if err := Run(opts); err != nil {
		t.Fatalf("check after install: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "buf.gen.client.yaml")); err != nil {
		t.Fatal(err)
	}
	opts.Stdout = &strings.Builder{}
	if err := Run(opts); err == nil {
		t.Fatalf("check passed with missing buf.gen.client.yaml")
	}
	dry := installOptions(root, "staff", &recordingRunner{t: t}, "client-contract")
	dry.DryRun = true
	var out strings.Builder
	dry.Stdout = &out
	if err := Run(dry); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !strings.Contains(out.String(), "write buf.gen.client.yaml") {
		t.Errorf("dry run plan lacks client contract file:\n%s", out.String())
	}
	assertMissing(t, root, "buf.gen.client.yaml")
}

func TestInstallClientContractRollsBackProjectFiles(t *testing.T) {
	root := newFixtureInterfaceApp(t, "staff")
	runner := &recordingRunner{t: t, failAt: "wire"}
	if err := Run(installOptions(root, "staff", runner, "client-contract")); err == nil {
		t.Fatalf("install with failing wire succeeded")
	}
	for _, rel := range []string{
		"buf.gen.client.yaml",
		"clients/packages/types/package.json",
		"clients/packages/types/pnpm-lock.yaml",
		"clients/packages/types/.gitignore",
		"script/gen.d/client-contract.sh",
		"script/setup.d/client-contract.sh",
	} {
		assertMissing(t, root, rel)
	}
}

func readMetaForTest(root string) (meta.Record, error) {
	return meta.Load(meta.ProjectRoot(root))
}

func writeMetaForTest(t *testing.T, root string, rec meta.Record) {
	t.Helper()
	if err := meta.WriteFile(meta.ProjectRoot(root), rec); err != nil {
		t.Fatal(err)
	}
}

func TestInstalledGenAndSetupHooksExecute(t *testing.T) {
	root := newFixtureApp(t, "fulfillment")
	if err := Run(installOptions(root, "fulfillment", &recordingRunner{t: t}, "sqlc")); err != nil {
		t.Fatalf("install sqlc: %v", err)
	}
	writeFixtureFile(t, root, "app/service/fulfillment/sqlc.yaml", "version: \"2\"\n")
	bin := t.TempDir()
	logPath := filepath.Join(bin, "calls.log")
	fakeGo := filepath.Join(bin, "go")
	if err := os.WriteFile(fakeGo, []byte("#!/usr/bin/env bash\nprintf 'go:%s:%s\\n' \"$PWD\" \"$*\" >> \"$FAKE_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	runScript := func(script string, env ...string) {
		t.Helper()
		cmd := exec.Command("bash", filepath.Join(root, filepath.FromSlash(script)), root)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), append([]string{"FAKE_LOG=" + logPath, "GO=" + fakeGo, "PATH=" + bin + ":" + os.Getenv("PATH")}, env...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s failed: %v\n%s", script, err, out)
		}
	}
	runScript("script/gen.d/sqlc.sh")
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	calls := string(logData)
	if !strings.Contains(calls, "go:") || !strings.Contains(calls, "tool sqlc generate") || !strings.Contains(calls, "app/service/fulfillment") {
		t.Errorf("sqlc gen hook calls = %q", calls)
	}

	contractRoot := newFixtureInterfaceApp(t, "staff")
	if err := Run(installOptions(contractRoot, "staff", &recordingRunner{t: t}, "client-contract")); err != nil {
		t.Fatalf("install client-contract: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(contractRoot, "app", "interface", "staff"), 0o755); err != nil {
		t.Fatal(err)
	}
	contractLog := filepath.Join(bin, "client.log")
	fakeBuf := filepath.Join(bin, "buf")
	if err := os.WriteFile(fakeBuf, []byte("#!/usr/bin/env bash\nprintf 'buf:%s\\n' \"$*\" >> \"$FAKE_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	fakePnpm := filepath.Join(bin, "pnpm")
	if err := os.WriteFile(fakePnpm, []byte("#!/usr/bin/env bash\nprintf 'pnpm:%s\\n' \"$*\" >> \"$FAKE_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, script := range []string{"script/gen.d/client-contract.sh", "script/setup.d/client-contract.sh"} {
		cmd := exec.Command("bash", filepath.Join(contractRoot, filepath.FromSlash(script)), contractRoot)
		cmd.Dir = contractRoot
		cmd.Env = append(os.Environ(), "FAKE_LOG="+contractLog, "PATH="+bin+":"+os.Getenv("PATH"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s failed: %v\n%s", script, err, out)
		}
	}
	logData, err = os.ReadFile(contractLog)
	if err != nil {
		t.Fatal(err)
	}
	calls = string(logData)
	for _, want := range []string{
		"buf:generate --template buf.gen.client.yaml --path api/staff/v1",
		"pnpm:--dir " + filepath.Join(contractRoot, "clients", "packages", "types") + " install --frozen-lockfile",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("client-contract hooks lack %q:\n%s", want, calls)
		}
	}
}
