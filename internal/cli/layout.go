package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type layout struct {
	root    string
	url     string
	ref     string
	cleanup func() error
}

// describe returns the summary label for the layout source, naming the git ref
// when the layout came from a URL.
func (l *layout) describe() string {
	if l.url != "" {
		ref := l.ref
		if ref == "" {
			ref = "default HEAD"
		}
		return fmt.Sprintf("git %s (ref: %s)", l.url, ref)
	}
	return fmt.Sprintf("local (%s)", l.root)
}

// resolveLayout turns a --layout value into a layout root. Git URLs are cloned
// into a system temporary directory; callers must invoke cleanup when done.
func resolveLayout(spec, ref string) (*layout, error) {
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
func cloneGitLayout(url, ref string) (*layout, error) {
	tmp, err := os.MkdirTemp("", "kratos-kit-layout-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary directory for layout %s: %v", url, err)
	}
	cleanup := func() error { return os.RemoveAll(tmp) }
	fail := func(err error) (*layout, error) {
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
	return &layout{root: canonicalPath(tmp), url: url, ref: ref, cleanup: cleanup}, nil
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

// entryKind is the git index mode of a tracked entry. It centralises the four
// modes `new` understands.
type entryKind string

const (
	kindRegular    entryKind = "100644"
	kindExecutable entryKind = "100755"
	kindSymlink    entryKind = "120000"
	kindGitlink    entryKind = "160000"
)

func (k entryKind) executable() bool { return k == kindExecutable }
func (k entryKind) symlink() bool    { return k == kindSymlink }
func (k entryKind) gitlink() bool    { return k == kindGitlink }

// layoutEntry is one tracked path to copy. The kind captures both the file
// mode and how to materialise the entry.
type layoutEntry struct {
	path string
	kind entryKind
}

// requireGit fails early with an actionable error when the git executable is
// missing, before any target directory is created.
func requireGit() error {
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git executable not found in PATH; kratos-kit new requires git")
	}
	return nil
}

// loadLocalLayout validates that path is the root of a git work tree and
// records its canonical root.
func loadLocalLayout(path string) (*layout, error) {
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
	return &layout{root: canonicalPath(abs)}, nil
}

// trackedEntries enumerates the tracked, non-excluded entries to copy and
// returns warnings for entries present in the index but skipped: gitlinks
// (submodules) and tracked files deleted from the working tree. Untracked files
// also produce warnings. Excluded paths are dropped before the existence check,
// so a deleted excluded file does not warn.
func (l *layout) trackedEntries() ([]layoutEntry, []string, error) {
	raw, err := gitOutput(l.root, "ls-files", "-s", "-z")
	if err != nil {
		return nil, nil, fmt.Errorf("list tracked files in layout %s: %v", l.root, err)
	}

	var entries []layoutEntry
	var warnings []string
	for _, entry := range parseIndex(raw) {
		if isExcluded(entry.path) {
			continue
		}
		if entry.kind.gitlink() {
			warnings = append(warnings, "submodule entry skipped: "+entry.path)
			continue
		}
		src := filepath.Join(l.root, filepath.FromSlash(entry.path))
		if _, err := os.Lstat(src); err != nil {
			if os.IsNotExist(err) {
				warnings = append(warnings, "tracked file missing from working tree, skipped: "+entry.path)
				continue
			}
			return nil, nil, fmt.Errorf("inspect tracked file %s: %v", entry.path, err)
		}
		entries = append(entries, entry)
	}

	untracked, err := gitOutput(l.root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, nil, fmt.Errorf("list untracked files in layout %s: %v", l.root, err)
	}
	for _, path := range parseNul(untracked) {
		warnings = append(warnings, "untracked file not copied: "+path)
	}
	return entries, warnings, nil
}

func parseIndex(raw []byte) []layoutEntry {
	var entries []layoutEntry
	for _, record := range bytes.Split(raw, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			continue
		}
		fields := strings.Fields(string(record[:tab]))
		if len(fields) < 3 || fields[2] != "0" {
			continue
		}
		entries = append(entries, layoutEntry{
			path: string(record[tab+1:]),
			kind: entryKind(fields[0]),
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	return entries
}

func parseNul(raw []byte) []string {
	var paths []string
	for _, record := range bytes.Split(raw, []byte{0}) {
		if len(record) != 0 {
			paths = append(paths, string(record))
		}
	}
	return paths
}

func isExcluded(path string) bool {
	for _, prefix := range []string{
		".git/",
		"_output/",
		".tmp/",
		"app/",
		"api/",
		"deploy/compose/services/",
		"clients/packages/types/src/gen/",
	} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	if strings.HasSuffix(path, ".pb.go") {
		return true
	}
	return path == "docs/openapi/openapi.yaml"
}

func validateTarget(target, layoutRoot string) error {
	if isWithin(layoutRoot, target) {
		return fmt.Errorf("target directory %s is inside the layout %s", target, layoutRoot)
	}
	info, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("inspect target directory %s: %v", target, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("target %s is not a directory", target)
	}
	dirEntries, err := os.ReadDir(target)
	if err != nil {
		return fmt.Errorf("read target directory %s: %v", target, err)
	}
	var unexpected []string
	for _, entry := range dirEntries {
		if entry.Name() != ".git" {
			unexpected = append(unexpected, entry.Name())
		}
	}
	if len(unexpected) != 0 {
		return fmt.Errorf("target directory %s is not empty; found %s", target, strings.Join(unexpected, ", "))
	}
	return nil
}

func isWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// copyEntries writes every entry to the target and returns the number of text
// files whose content was rewritten. Symlinks are recreated without following
// them and binary content is copied byte-for-byte.
func copyEntries(layoutRoot, target string, entries []layoutEntry, rewriter *identityRewriter) (int, error) {
	rewritten := 0
	for _, entry := range entries {
		src := filepath.Join(layoutRoot, filepath.FromSlash(entry.path))
		dst := filepath.Join(target, filepath.FromSlash(entry.path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return rewritten, fmt.Errorf("create directory for %s: %v", entry.path, err)
		}
		if entry.kind.symlink() {
			linkTarget, err := os.Readlink(src)
			if err != nil {
				return rewritten, fmt.Errorf("read symlink %s: %v", entry.path, err)
			}
			if err := os.Symlink(linkTarget, dst); err != nil {
				return rewritten, fmt.Errorf("create symlink %s: %v", entry.path, err)
			}
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return rewritten, fmt.Errorf("read %s: %v", entry.path, err)
		}
		if rewriter != nil && !isBinaryContent(data) {
			rewrittenData, changed := rewriter.rewrite(data)
			data = rewrittenData
			if changed {
				rewritten++
			}
		}
		perm := os.FileMode(0o644)
		if entry.kind.executable() {
			perm = 0o755
		}
		if err := os.WriteFile(dst, data, perm); err != nil {
			return rewritten, fmt.Errorf("write %s: %v", entry.path, err)
		}
		if entry.kind.executable() {
			if err := os.Chmod(dst, 0o755); err != nil {
				return rewritten, fmt.Errorf("set executable mode on %s: %v", entry.path, err)
			}
		}
	}
	return rewritten, nil
}

func gitOutput(dir string, args ...string) ([]byte, error) {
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

func canonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}
