// Package layout resolves the --layout source: a local git work tree or a
// temporary clone of a git URL. It owns the layout's identity, ref/commit
// pinning, tracked entries and the metadata record, so project new and
// project init share one implementation.
package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dxinli/kratos-kit/internal/gitsource"
)

// Source is the resolved source of a project skeleton: a local git work tree,
// a temporary clone of a git URL, or the extracted built-in layout.
type Source struct {
	root    string
	url     string
	ref     string
	builtin bool
	cleanup func() error
}

// Root returns the layout work tree root.
func (s *Source) Root() string { return s.root }

// Describe returns the summary label for the layout source, naming the git ref
// when the layout came from a URL.
func (s *Source) Describe() string {
	if s.builtin {
		return "builtin"
	}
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
	if gitsource.LooksLikeURL(spec) {
		return cloneGitLayout(spec, ref)
	}
	if ref != "" {
		return nil, fmt.Errorf("--ref requires a git URL layout; %s is a local path", spec)
	}
	return loadLocalLayout(spec)
}

// cloneGitLayout fetches a git URL layout into a temporary directory using the
// shared gitsource clone rules. The caller owns cleanup on success.
func cloneGitLayout(url, ref string) (*Source, error) {
	clone, err := gitsource.CloneRepo(gitsource.CloneOptions{
		URL:     url,
		Ref:     ref,
		Kind:    "layout",
		RefFlag: "--ref",
	})
	if err != nil {
		return nil, err
	}
	return &Source{root: clone.Root, url: url, ref: ref, cleanup: clone.Cleanup}, nil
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

	top, err := gitsource.GitOutput(abs, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("layout %s is not a git work tree: %v", path, err)
	}
	topAbs := strings.TrimSpace(string(top))
	canonical := gitsource.CanonicalPath(abs)
	if gitsource.CanonicalPath(topAbs) != canonical {
		return nil, fmt.Errorf("layout %s is not a git work tree root (repository root is %s)", path, topAbs)
	}
	return &Source{root: canonical}, nil
}
