package new_test

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/project/internal/projecttest"
	projectnew "github.com/dxinli/kratos-kit/internal/command/project/new"
)

const (
	appReadme = "# app\n\n应用按类型分布在 `app/<layer>/<svc>/`：`service` 与 `admin` 是只开 gRPC 的领域服务，`interface` 是只暴露 HTTP 的接入层。\n用 `kratos-kit app new <name> --service|--admin|--interface` 生成骨架；`admin` 的骨架、端口与组件能力与 `service` 一致，仅输出到 `app/admin/<svc>`。\n"
	apiReadme = "# api\n\n对外契约按服务分布在 `api/<svc>/v1/`，只放 `.proto` 与生成的 Go；由 `kratos-kit app new` / `gen proto` / `gen api` 生成。\n"
)

// run executes the project new command directly, mirroring the root's error
// handling: errors become exit code 1 and a single "Error:" line on stderr.
func run(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := projectnew.NewCommand(nil, nil)
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceErrors = true
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(&errOut, "Error: %v\n", err)
		code = 1
	}
	return out.String(), errOut.String(), code
}

// mustRunNew executes project new with the required flags plus extra, and
// fails the test unless it succeeds. It returns the captured stdout and
// stderr.
func mustRunNew(t *testing.T, layout, target, module string, extra ...string) (stdout, stderr string) {
	t.Helper()
	args := []string{target, "--layout", layout, "--module", module}
	args = append(args, extra...)
	stdout, stderr, code := run(t, args...)
	if code != 0 {
		t.Fatalf("project new exit code = %d, want 0; stderr:\n%s", code, stderr)
	}
	return stdout, stderr
}

func newTestLayout(t *testing.T) string {
	t.Helper()
	return projecttest.NewLayout(t, filepath.Join("testdata", "layout"))
}

func newTestTarget(t *testing.T, name string) string {
	t.Helper()
	return projecttest.NewTarget(t, name)
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return projecttest.RunGit(t, dir, args...)
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	projecttest.CopyTree(t, src, dst)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	projecttest.WriteFile(t, path, content)
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	return projecttest.MustRead(t, path)
}

func assertFile(t *testing.T, root, rel, want string) {
	t.Helper()
	projecttest.AssertFile(t, root, rel, want)
}

func assertMissing(t *testing.T, root, rel string) {
	t.Helper()
	projecttest.AssertMissing(t, root, rel)
}

func assertEmptyDir(t *testing.T, root, rel string) {
	t.Helper()
	projecttest.AssertEmptyDir(t, root, rel)
}

func assertContains(t *testing.T, haystack, needle string) {
	t.Helper()
	projecttest.AssertContains(t, haystack, needle)
}
