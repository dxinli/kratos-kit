package layout_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
			bin := t.TempDir()
			logPath := filepath.Join(bin, "calls.log")
			compose := filepath.Join(bin, "compose")
			goose := filepath.Join(bin, "goose")
			if err := os.WriteFile(compose, []byte(`#!/usr/bin/env bash
printf 'compose %s\n' "$*" >> "$FAKE_LOG"
case "$*" in
  *"SELECT 1 FROM pg_database"*) printf '%s' "$FAKE_DB_EXISTS" ;;
esac
`), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(goose, []byte(`#!/usr/bin/env bash
printf 'goose %s\n' "$*" >> "$FAKE_LOG"
`), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", script, "migrate", "svc")
			cmd.Env = append(os.Environ(),
				"ROOT_DIR="+root,
				"APP_DIR="+appDir,
				"COMPOSE="+compose,
				"GOOSE="+goose,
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
			if !strings.Contains(calls, "goose -dir migrations postgres ") || !strings.HasSuffix(strings.TrimSpace(calls), "up") {
				t.Errorf("goose migration was not invoked:\n%s", calls)
			}
		})
	}
}
