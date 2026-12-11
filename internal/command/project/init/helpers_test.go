package init_test

import (
	"testing"

	"github.com/dxinli/kratos-kit/internal/command/project/internal/projecttest"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	projecttest.WriteFile(t, path, content)
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	return projecttest.MustRead(t, path)
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return projecttest.RunGit(t, dir, args...)
}
