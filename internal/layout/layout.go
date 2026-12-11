// Package layout resolves the --layout source: a local git work tree or a
// temporary clone of a git URL. It owns the layout's identity, ref/commit
// pinning, tracked entries and the metadata record, so project new and
// project init share one implementation.
package layout

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Source is the resolved source of a project skeleton: either a local git
// work tree or a temporary clone of a git URL.
type Source struct {
	root    string
	url     string
	ref     string
	cleanup func() error
}

// Root returns the layout work tree root.
func (s *Source) Root() string { return s.root }

// Describe returns the summary label for the layout source, naming the git ref
// when the layout came from a URL.
func (s *Source) Describe() string {
	if s.url != "" {
		ref := s.ref
		if ref == "" {
			ref = "default HEAD"
		}
		return fmt.Sprintf("git %s (ref: %s)", s.url, ref)
	}
	return fmt.Sprintf("local (%s)", s.root)
}

// Cleanup removes a temporary clone. It is safe to call on a local layout or a
// nil source.
func (s *Source) Cleanup() error {
	if s == nil || s.cleanup == nil {
		return nil
	}
	return s.cleanup()
}

// Resolve turns a --layout value into a Source. Git URLs are cloned into a
// system temporary directory; callers must invoke Cleanup when done.
func Resolve(spec, ref string) (*Source, error) {
	if looksLikeGitURL(spec) {
		return cloneGitLayout(spec, ref)
	}
	if ref != "" {
		return nil, fmt.Errorf("--ref requires a git URL layout; %s is a local path", spec)
	}
	return loadLocalLayout(spec)
}

// cloneGitLayout performs a full clone into a temporary directory and, when ref
// is set, checks out that branch, tag or commit and verifies it resolves to a
// commit. The temporary clone is removed on every failure path; the caller owns
// cleanup on success.
func cloneGitLayout(url, ref string) (*Source, error) {
	tmp, err := os.MkdirTemp("", "kratos-kit-layout-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary directory for layout %s: %v", url, err)
	}
	cleanup := func() error { return os.RemoveAll(tmp) }
	fail := func(err error) (*Source, error) {
		_ = cleanup()
		return nil, err
	}

	if _, err := gitOutput("", "clone", "--quiet", "--", url, tmp); err != nil {
		return fail(fmt.Errorf("clone layout %s: %v", url, err))
	}
	if ref != "" {
		commit, err := resolveGitRef(tmp, url, ref)
		if err != nil {
			return fail(err)
		}
		if _, err := gitOutput(tmp, "checkout", "--quiet", "--detach", commit); err != nil {
			return fail(fmt.Errorf("checkout --ref %q in layout %s: %v", ref, url, err))
		}
	}
	if _, err := gitOutput(tmp, "rev-parse", "--verify", "HEAD^{commit}"); err != nil {
		return fail(fmt.Errorf("layout %s does not resolve to a commit: %v", url, err))
	}
	return &Source{root: canonicalPath(tmp), url: url, ref: ref, cleanup: cleanup}, nil
}

// resolveGitRef maps a user-supplied branch, tag or commit in a fresh clone to
// a commit SHA. Branches are fetched into refs/remotes/origin/* by clone, so a
// plain branch name needs the remote-tracking fallback to resolve.
func resolveGitRef(root, url, ref string) (string, error) {
	candidates := []string{ref + "^{commit}"}
	if !strings.HasPrefix(ref, "refs/") {
		candidates = append(candidates, "refs/remotes/origin/"+ref+"^{commit}")
	}
	for _, candidate := range candidates {
		out, err := gitOutput(root, "rev-parse", "--verify", "--quiet", candidate)
		if err == nil {
			return strings.TrimSpace(string(out)), nil
		}
	}
	return "", fmt.Errorf("--ref %q not found in layout %s", ref, url)
}

// RequireGit fails early with an actionable error when the git executable is
// missing, before any target directory is created.
func RequireGit() error {
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git executable not found in PATH; kratos-kit project commands require git")
	}
	return nil
}

// loadLocalLayout validates that path is the root of a git work tree and
// records its canonical root.
func loadLocalLayout(path string) (*Source, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("invalid --layout %q: %v", path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("layout %s: %v", path, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("layout %s is not a directory", path)
	}

	top, err := gitOutput(abs, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("layout %s is not a git work tree: %v", path, err)
	}
	topAbs := strings.TrimSpace(string(top))
	if canonicalPath(topAbs) != canonicalPath(abs) {
		return nil, fmt.Errorf("layout %s is not a git work tree root (repository root is %s)", path, topAbs)
	}
	return &Source{root: canonicalPath(abs)}, nil
}
