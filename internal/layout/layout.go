// Package layout resolves the --layout source: a local git work tree or a
// temporary clone of a git URL. It owns the layout's identity, ref/commit
// pinning, tracked entries and the metadata record, so project new and
// project init share one implementation.
package layout

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	if looksLikeGitURL(spec) {
		return cloneGitLayout(spec, ref)
	}
	if ref != "" {
		return nil, fmt.Errorf("--ref requires a git URL layout; %s is a local path", spec)
	}
	return loadLocalLayout(spec)
}

// cloneGitLayout fetches a git URL layout into a temporary directory at depth
// 1. It initialises an empty repository and fetches the requested ref (the
// remote HEAD when ref is empty) instead of calling git clone: clone --branch
// accepts only branch and tag names, not commit ids, and an explicit fetch
// downloads exactly one commit instead of the layout's history.
//
// A commit id the server will not serve by want (abbreviated ids, servers with
// uploadpack.allowReachableSHA1InWant off) falls back to a full fetch resolved
// locally, preserving the pre-shallow behaviour at the cost of a slow path.
// The temporary clone is removed on every failure path; the caller owns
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

	if _, err := gitOutput("", "init", "--quiet", tmp); err != nil {
		return fail(fmt.Errorf("initialise temporary clone for layout %s: %v", url, err))
	}
	if _, err := gitOutput(tmp, "remote", "add", "origin", "--", url); err != nil {
		return fail(fmt.Errorf("clone layout %s: %v", url, err))
	}

	refspec := ref
	if refspec == "" {
		refspec = "HEAD"
	}
	target, err := fetchLayoutRef(tmp, url, refspec, ref)
	if err != nil {
		return fail(err)
	}
	if _, err := gitOutput(tmp, "checkout", "--quiet", "--detach", target); err != nil {
		return fail(fmt.Errorf("checkout --ref %q in layout %s: %v", ref, url, err))
	}
	if _, err := gitOutput(tmp, "rev-parse", "--verify", "HEAD^{commit}"); err != nil {
		return fail(fmt.Errorf("layout %s does not resolve to a commit: %v", url, err))
	}
	return &Source{root: canonicalPath(tmp), url: url, ref: ref, cleanup: cleanup}, nil
}

// fetchLayoutRef fetches refspec at depth 1 and returns the revision to check
// out. A ref the remote does not advertise is reported as a bad --ref rather
// than a transport failure; a commit id the shallow fetch cannot serve goes
// through fullFetchCommit.
func fetchLayoutRef(root, url, refspec, ref string) (string, error) {
	if _, err := gitOutput(root, "fetch", "--quiet", "--depth", "1", "--no-tags", "origin", "--", refspec); err != nil {
		if ref != "" && looksLikeCommitID(ref) {
			return fullFetchCommit(root, url, ref)
		}
		if ref != "" && remoteRefMissing(root, ref) {
			return "", fmt.Errorf("--ref %q not found in layout %s", ref, url)
		}
		return "", fmt.Errorf("clone layout %s: %v", url, err)
	}
	return "FETCH_HEAD", nil
}

// fullFetchCommit is the slow path for a commit id the shallow fetch could not
// serve: it fetches every branch and tag at full depth and resolves ref
// locally, the way a full clone used to. It keeps abbreviated commit ids
// working and keeps full ids working on servers that reject want-by-SHA.
func fullFetchCommit(root, url, ref string) (string, error) {
	if _, err := gitOutput(root, "fetch", "--quiet", "--no-tags", "origin",
		"+refs/heads/*:refs/remotes/origin/*", "+refs/tags/*:refs/tags/*"); err != nil {
		return "", fmt.Errorf("clone layout %s: %v", url, err)
	}
	return resolveGitRef(root, url, ref)
}

// resolveGitRef maps a branch, tag or abbreviated commit id in a full fetch to
// a commit SHA. Branches are fetched into refs/remotes/origin/*, so a plain
// branch name needs the remote-tracking fallback to resolve.
func resolveGitRef(root, url, ref string) (string, error) {
	candidates := []string{ref + "^{commit}"}
	if !strings.HasPrefix(ref, "refs/") {
		candidates = append(candidates,
			"refs/remotes/origin/"+ref+"^{commit}",
			"refs/tags/"+ref+"^{commit}")
	}
	for _, candidate := range candidates {
		out, err := gitOutput(root, "rev-parse", "--verify", "--quiet", candidate)
		if err == nil {
			return strings.TrimSpace(string(out)), nil
		}
	}
	return "", fmt.Errorf("--ref %q not found in layout %s", ref, url)
}

// looksLikeCommitID reports whether ref is a full or abbreviated hex object id
// rather than a branch or tag name.
func looksLikeCommitID(ref string) bool {
	if len(ref) < 4 || len(ref) > 40 {
		return false
	}
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// remoteRefMissing distinguishes a mistyped --ref from a transport failure by
// asking the remote whether it advertises a matching ref. Only the remote's
// "no match" exit code counts as missing: a failing ls-remote (credentials,
// network) keeps the fetch error, which names the underlying cause.
func remoteRefMissing(root, ref string) bool {
	err := exec.Command("git", "-C", root, "ls-remote", "--exit-code", "--", "origin", ref).Run()
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	return ok && exitErr.ExitCode() == 2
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
	canonical := canonicalPath(abs)
	if canonicalPath(topAbs) != canonical {
		return nil, fmt.Errorf("layout %s is not a git work tree root (repository root is %s)", path, topAbs)
	}
	return &Source{root: canonical}, nil
}
