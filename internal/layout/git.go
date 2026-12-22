package layout

import "github.com/dxinli/kratos-kit/internal/gitsource"

// gitOutput runs git, optionally in dir, and folds stderr into the returned
// error so failures carry git's own message.
func gitOutput(dir string, args ...string) ([]byte, error) {
	return gitsource.GitOutput(dir, args...)
}

func canonicalPath(path string) string {
	return gitsource.CanonicalPath(path)
}

// RequireGit fails early with an actionable error when the git executable is
// missing, before any target directory is created.
func RequireGit() error {
	return gitsource.RequireGit()
}
