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

func TestDeployMigrateDatabaseExistenceCheck(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(repo, "layout", "script", "deploy.sh")
	cases := []struct {
		name       string
		existsOut  string
		wantCreate bool
	}{
		{name: "existing database is not recreated", existsOut: "1\n", wantCreate: false},
		{name: "missing database is created", existsOut: "", wantCreate: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/testproj\n\ngo 1.27\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			appDir := filepath.Join(root, "app", "service", "svc")
			if err := os.MkdirAll(filepath.Join(appDir, "migrations"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeDevScript(t, root, "postgres", "dev/script.sh.tmpl")
			writeDevScript(t, root, "sqlc", "dev/script.sh.tmpl")
			bin := t.TempDir()
			logPath := filepath.Join(bin, "calls.log")
			compose := filepath.Join(bin, "compose")
			goTool := filepath.Join(bin, "go")
			if err := os.WriteFile(compose, []byte(`#!/usr/bin/env bash
printf 'compose %s\n' "$*" >> "$FAKE_LOG"
case "$*" in
  *"SELECT 1 FROM pg_database"*) printf '%s' "$FAKE_DB_EXISTS" ;;
esac
`), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(goTool, []byte(`#!/usr/bin/env bash
printf 'go %s\n' "$*" >> "$FAKE_LOG"
`), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", script, "migrate", "svc")
			cmd.Env = append(os.Environ(),
				"ROOT_DIR="+root,
				"APP_DIR="+appDir,
				"COMPOSE="+compose,
				"GO="+goTool,
				"ENV_FILE="+filepath.Join(root, ".env.dev"),
				"POSTGRES_USER=app",
				"POSTGRES_HOST_PORT=5432",
				"FAKE_LOG="+logPath,
				"FAKE_DB_EXISTS="+tc.existsOut,
			)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("deploy.sh migrate failed: %v\n%s", err, out)
			}
			data, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatalf("read call log: %v", err)
			}
			calls := string(data)
			if got := strings.Contains(calls, "CREATE DATABASE"); got != tc.wantCreate {
				t.Errorf("CREATE DATABASE called = %v, want %v:\n%s", got, tc.wantCreate, calls)
			}
			if !strings.Contains(calls, "SELECT 1 FROM pg_database") {
				t.Errorf("database existence query was not issued:\n%s", calls)
			}
			if !strings.Contains(calls, "go tool goose -dir migrations postgres ") || !strings.HasSuffix(strings.TrimSpace(calls), "up") {
				t.Errorf("goose migration was not invoked:\n%s", calls)
			}
		})
	}
}

// writeDevScript materializes one component-owned dev hook script into the
// fixture project, mirroring what app component add installs.
func writeDevScript(t *testing.T, root, name, src string) {
	t.Helper()
	catalog := &component.EmbeddedCatalog{}
	fsys, err := catalog.Open(name)
	if err != nil {
		t.Fatalf("open component %s: %v", name, err)
	}
	data, err := fs.ReadFile(fsys, src)
	if err != nil {
		t.Fatalf("read %s/%s: %v", name, src, err)
	}
	target := filepath.Join(root, "deploy", "compose", "dev", name+".sh")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDeployMigrateSkipsAppWithoutApplicableHook(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(repo, "layout", "script", "deploy.sh")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/testproj\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	appDir := filepath.Join(root, "app", "service", "svc")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeDevScript(t, root, "postgres", "dev/script.sh.tmpl")
	writeDevScript(t, root, "sqlc", "dev/script.sh.tmpl")

	logPath := filepath.Join(t.TempDir(), "calls.log")
	cmd := exec.Command("bash", script, "migrate", "svc")
	cmd.Env = append(os.Environ(),
		"ROOT_DIR="+root,
		"APP_DIR="+appDir,
		"COMPOSE=true",
		"GOOSE=true",
		"ENV_FILE="+filepath.Join(root, ".env.dev"),
		"FAKE_LOG="+logPath,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("deploy.sh migrate without migrations failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "no applicable migrations") {
		t.Errorf("output lacks skip notice:\n%s", out)
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Errorf("migrate ran hooks for an app without applicable migrations: %v", err)
	}
}
