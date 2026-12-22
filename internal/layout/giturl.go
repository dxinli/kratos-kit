package layout

import "github.com/dxinli/kratos-kit/internal/gitsource"

// looksLikeGitURL reports whether a --layout value denotes a remote repository
// rather than a local path.
func looksLikeGitURL(layout string) bool {
	return gitsource.LooksLikeURL(layout)
}
