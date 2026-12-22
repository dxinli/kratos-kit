package layout_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dxinli/kratos-kit/internal/component"
)

// TestLayoutDevInfrastructureIsGeneric guards the ownership boundary: layout
// keeps only the empty compose entry, env skeleton and generic deploy driver;
// concrete services live in component catalog dev templates.
func TestLayoutDevInfrastructureIsGeneric(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	compose := readFile(t, filepath.Join(repo, "layout", "deploy", "compose", "docker-compose.dev.yml"))
	if !strings.Contains(compose, "services: {}") {
		t.Errorf("layout dev compose is not the generic entry:\n%s", compose)
	}
	for _, forbidden := range []string{"postgres", "redis", "rocketmq", "image:", "volumes:"} {
		if strings.Contains(strings.ToLower(compose), forbidden) {
			t.Errorf("layout dev compose contains component-specific content %q:\n%s", forbidden, compose)
		}
	}
	for _, rel := range []string{".env.example", ".env.ci"} {
		env := readFile(t, filepath.Join(repo, "layout", rel))
		for _, forbidden := range []string{"POSTGRES_", "REDIS_", "ROCKETMQ_", "postgres", "redis", "rocketmq"} {
			if strings.Contains(strings.ToLower(env), strings.ToLower(forbidden)) {
				t.Errorf("layout %s contains component-specific content %q:\n%s", rel, forbidden, env)
			}
		}
	}
	script := readFile(t, filepath.Join(repo, "layout", "script", "deploy.sh"))
	for _, forbidden := range []string{"postgres", "redis", "rocketmq", "psql", "goose", "sqlc"} {
		if strings.Contains(strings.ToLower(script), forbidden) {
			t.Errorf("layout deploy.sh contains component-specific content %q", forbidden)
		}
	}
}

func TestDeployLoadsComponentEnvWithProjectAndShellPrecedence(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(repo, "layout", "script", "deploy.sh")
	root := t.TempDir()
	writeFixture := func(rel, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture("go.mod", "module example.com/testproj\n\ngo 1.27\n")
	writeFixture("deploy/compose/dev/postgres.env", "POSTGRES_USER=component\nPOSTGRES_PASSWORD=component\nPOSTGRES_HOST_PORT=5433\n")
	writeFixture(".env.dev", "POSTGRES_PASSWORD=project\nPOSTGRES_HOST_PORT=9999\n")
	catalog := &component.EmbeddedCatalog{}
	fsys, err := catalog.Open("postgres")
	if err != nil {
		t.Fatal(err)
	}
	scriptData, err := fs.ReadFile(fsys, "dev/script.sh.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture("deploy/compose/dev/postgres.sh", string(scriptData))
	appDir := filepath.Join(root, "app", "service", "svc")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	fakeGo := filepath.Join(bin, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
printf '%s|%s|%s|%s\n' "$POSTGRES_USER" "$POSTGRES_PASSWORD" "$POSTGRES_HOST_PORT" "$SVC_DATABASE_DSN"
`), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", script, "run")
	cmd.Env = append(os.Environ(),
		"ROOT_DIR="+root,
		"APP=svc",
		"APP_DIR="+appDir,
		"GO="+fakeGo,
		"ENV_FILE="+filepath.Join(root, ".env.dev"),
		"UNITS=svc",
		"POSTGRES_USER=shell",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("deploy.sh run failed: %v\n%s", err, out)
	}
	got := strings.TrimSpace(string(out))
	want := "shell|project|9999|postgres://shell:project@127.0.0.1:9999/testproj_svc?sslmode=disable"
	if got != want {
		t.Errorf("env/DSN = %q, want %q", got, want)
	}
}
