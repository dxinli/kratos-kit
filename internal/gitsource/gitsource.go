// Package gitsource holds the shared git URL recognition, cloning and
// executable requirements used by both layout and preset resolution.
package gitsource

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GitOutput runs git, optionally in dir, and folds stderr into the returned
// error so failures carry git's own message.
func GitOutput(dir string, args ...string) ([]byte, error) {
	gitArgs := args
	if dir != "" {
		gitArgs = append([]string{"-C", dir}, args...)
	}
	cmd := exec.Command("git", gitArgs...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%v: %s", err, message)
	}
	return out, nil
}

// CanonicalPath resolves symlinks when possible and otherwise returns a clean
// path.
func CanonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

// LooksLikeURL reports whether a reference denotes a remote git repository
// rather than a local path. It recognises URL schemes, the conventional git@
// scp form, and scp-style [user@]host:path references.
func LooksLikeURL(ref string) bool {
	if strings.Contains(ref, "://") || strings.HasPrefix(ref, "git@") {
		return true
	}
	return looksLikeSCP(ref)
}

func looksLikeSCP(ref string) bool {
	if filepath.IsAbs(ref) || strings.HasPrefix(ref, "./") || strings.HasPrefix(ref, "../") {
		return false
	}
	userHost := ref
	hasUser := false
	if user, host, ok := strings.CutLast(ref, "@"); ok {
		if user == "" || strings.ContainsAny(user, `/\`) {
			return false
		}
		userHost = host
		hasUser = true
	}
	colon := strings.Index(userHost, ":")
	if colon <= 0 || colon == len(userHost)-1 {
		return false
	}
	host, path := userHost[:colon], userHost[colon+1:]
	if !validSCPHost(host) || path == "" || strings.ContainsAny(host, `/\`) {
		return false
	}
	// A single-letter host is a Windows drive specifier, not a remote host.
	if len(host) == 1 && isASCIIAlpha(host[0]) {
		return false
	}
	return strings.Contains(host, ".") || host == "localhost" || hasUser || strings.Contains(path, "/")
}

func validSCPHost(host string) bool {
	if host == "" {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// RequireGit fails early with an actionable error when git is missing.
func RequireGit() error {
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git executable not found in PATH; kratos-kit requires git")
	}
	return nil
}

// CloneOptions configures a shallow temporary clone. Kind names the source
// type in errors ("layout" or "preset") and RefFlag names the flag used to
// pin a ref ("--ref" or "--preset-ref").
type CloneOptions struct {
	URL     string
	Ref     string
	Kind    string
	RefFlag string
}

// Clone is a temporary git work tree checked out at a ref. Callers must call
// Cleanup when done.
type Clone struct {
	Root    string
	URL     string
	Ref     string
	Commit  string
	Cleanup func() error
}

// CloneRepo fetches URL into a temporary directory at depth 1. It initialises
// an empty repository and fetches the requested ref (the remote HEAD when ref
// is empty) instead of calling git clone: clone --branch accepts only branch
// and tag names, not commit ids, and an explicit fetch downloads exactly one
// commit instead of the repository history.
//
// A commit id the server will not serve by want falls back to a full fetch
// resolved locally. The temporary clone is removed on every failure path; the
// caller owns cleanup on success.
func CloneRepo(opts CloneOptions) (*Clone, error) {
	kind := opts.Kind
	if kind == "" {
		kind = "source"
	}
	refFlag := opts.RefFlag
	if refFlag == "" {
		refFlag = "--ref"
	}
	if err := RequireGit(); err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp("", "kratos-kit-"+kind+"-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary directory for %s %s: %v", kind, opts.URL, err)
	}
	cleanup := func() error { return os.RemoveAll(root) }
	fail := func(err error) (*Clone, error) {
		_ = cleanup()
		return nil, err
	}

	if _, err := GitOutput("", "init", "--quiet", root); err != nil {
		return fail(fmt.Errorf("initialise temporary clone for %s %s: %v", kind, opts.URL, err))
	}
	if _, err := GitOutput(root, "remote", "add", "origin", "--", opts.URL); err != nil {
		return fail(fmt.Errorf("clone %s %s: %v", kind, opts.URL, err))
	}

	refspec := opts.Ref
	if refspec == "" {
		refspec = "HEAD"
	}
	target, err := fetchRef(root, opts, refspec)
	if err != nil {
		return fail(err)
	}
	if _, err := GitOutput(root, "checkout", "--quiet", "--detach", target); err != nil {
		return fail(fmt.Errorf("checkout %s %q in %s %s: %v", refFlag, opts.Ref, kind, opts.URL, err))
	}
	out, err := GitOutput(root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return fail(fmt.Errorf("%s %s does not resolve to a commit: %v", kind, opts.URL, err))
	}
	return &Clone{
		Root:    CanonicalPath(root),
		URL:     opts.URL,
		Ref:     opts.Ref,
		Commit:  strings.TrimSpace(string(out)),
		Cleanup: cleanup,
	}, nil
}

func fetchRef(root string, opts CloneOptions, refspec string) (string, error) {
	kind := opts.Kind
	if kind == "" {
		kind = "source"
	}
	refFlag := opts.RefFlag
	if refFlag == "" {
		refFlag = "--ref"
	}
	if _, err := GitOutput(root, "fetch", "--quiet", "--depth", "1", "--no-tags", "origin", "--", refspec); err != nil {
		if opts.Ref != "" && looksLikeCommitID(opts.Ref) {
			return fullFetchCommit(root, opts)
		}
		if opts.Ref != "" && remoteRefMissing(root, opts.Ref) {
			return "", fmt.Errorf("%s %q not found in %s %s", refFlag, opts.Ref, kind, opts.URL)
		}
		return "", fmt.Errorf("clone %s %s: %v", kind, opts.URL, err)
	}
	return "FETCH_HEAD", nil
}

func fullFetchCommit(root string, opts CloneOptions) (string, error) {
	kind := opts.Kind
	if kind == "" {
		kind = "source"
	}
	if _, err := GitOutput(root, "fetch", "--quiet", "--no-tags", "origin",
		"+refs/heads/*:refs/remotes/origin/*", "+refs/tags/*:refs/tags/*"); err != nil {
		return "", fmt.Errorf("clone %s %s: %v", kind, opts.URL, err)
	}
	return resolveGitRef(root, opts, opts.Ref)
}

func resolveGitRef(root string, opts CloneOptions, ref string) (string, error) {
	kind := opts.Kind
	if kind == "" {
		kind = "source"
	}
	refFlag := opts.RefFlag
	if refFlag == "" {
		refFlag = "--ref"
	}
	candidates := []string{ref + "^{commit}"}
	if !strings.HasPrefix(ref, "refs/") {
		candidates = append(candidates,
			"refs/remotes/origin/"+ref+"^{commit}",
			"refs/tags/"+ref+"^{commit}")
	}
	for _, candidate := range candidates {
		out, err := GitOutput(root, "rev-parse", "--verify", "--quiet", candidate)
		if err == nil {
			return strings.TrimSpace(string(out)), nil
		}
	}
	return "", fmt.Errorf("%s %q not found in %s %s", refFlag, ref, kind, opts.URL)
}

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

func remoteRefMissing(root, ref string) bool {
	err := exec.Command("git", "-C", root, "ls-remote", "--exit-code", "--", "origin", ref).Run()
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	return ok && exitErr.ExitCode() == 2
}
