package layout

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dxinli/kratos-kit/internal/gitsource"
	"github.com/dxinli/kratos-kit/internal/meta"
)

// Record turns a resolved source into project metadata fields: a git URL is
// pinned with its resolved ref and commit; a local path is stored relative to
// the project root with forward slashes.
func Record(projectRoot string, src *Source) (meta.Project, error) {
	project := meta.Project{}
	if src.builtin {
		project.Layout = "builtin"
		return project, nil
	}
	if src.url != "" {
		commit, err := resolveCommit(src.root)
		if err != nil {
			return meta.Project{}, err
		}
		project.Layout = src.url
		if src.ref != "" {
			project.Ref = src.ref
		}
		project.Commit = commit
		return project, nil
	}
	rel, err := filepath.Rel(projectRoot, src.root)
	if err != nil {
		return meta.Project{}, fmt.Errorf("layout %s: %v", src.root, err)
	}
	project.Layout = filepath.ToSlash(rel)
	return project, nil
}

// resolveCommit resolves the current commit of a cloned layout so git URL
// registrations are pinned like local registrations are.
func resolveCommit(root string) (string, error) {
	out, err := gitsource.GitOutput(root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", fmt.Errorf("layout does not resolve to a commit: %v", err)
	}
	return strings.TrimSpace(string(out)), nil
}
