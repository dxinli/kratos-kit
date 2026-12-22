package layout

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/gitsource"
)

// Kind is the git index mode of a tracked entry. It centralises the four
// modes project new understands.
type Kind string

const (
	// KindRegular is a regular file.
	KindRegular Kind = "100644"
	// KindExecutable is a regular file with the executable bit.
	KindExecutable Kind = "100755"
	// KindSymlink is a symbolic link.
	KindSymlink Kind = "120000"
	// KindGitlink is a submodule entry.
	KindGitlink Kind = "160000"
)

// Executable reports whether the entry is an executable regular file.
func (k Kind) Executable() bool { return k == KindExecutable }

// Symlink reports whether the entry is a symbolic link.
func (k Kind) Symlink() bool { return k == KindSymlink }

// Gitlink reports whether the entry is a submodule.
func (k Kind) Gitlink() bool { return k == KindGitlink }

// Entry is one tracked path to copy. The kind captures both the file mode and
// how to materialise the entry.
type Entry struct {
	Path string
	Kind Kind
}

// TrackedEntries enumerates the tracked entries to copy and returns warnings
// for entries present in the index but skipped: gitlinks (submodules) and
// tracked files deleted from the working tree. Untracked files also produce
// warnings. Paths accepted by exclude are dropped before the existence check,
// so a deleted excluded file does not warn.
func (s *Source) TrackedEntries(exclude func(string) bool) ([]Entry, []string, error) {
	if s.builtin {
		return s.builtinEntries(exclude)
	}
	raw, err := gitsource.GitOutput(s.root, "ls-files", "-s", "-z")
	if err != nil {
		return nil, nil, fmt.Errorf("list tracked files in layout %s: %v", s.root, err)
	}

	var entries []Entry
	var warnings []string
	for _, entry := range parseIndex(raw) {
		if exclude != nil && exclude(entry.Path) {
			continue
		}
		if entry.Kind.Gitlink() {
			warnings = append(warnings, "submodule entry skipped: "+entry.Path)
			continue
		}
		src := filepath.Join(s.root, filepath.FromSlash(entry.Path))
		if _, err := os.Lstat(src); err != nil {
			if os.IsNotExist(err) {
				warnings = append(warnings, "tracked file missing from working tree, skipped: "+entry.Path)
				continue
			}
			return nil, nil, fmt.Errorf("inspect tracked file %s: %v", entry.Path, err)
		}
		entries = append(entries, entry)
	}

	untracked, err := gitsource.GitOutput(s.root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, nil, fmt.Errorf("list untracked files in layout %s: %v", s.root, err)
	}
	for _, path := range parseNul(untracked) {
		warnings = append(warnings, "untracked file not copied: "+path)
	}
	return entries, warnings, nil
}

func parseIndex(raw []byte) []Entry {
	var entries []Entry
	for record := range bytes.SplitSeq(raw, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		meta, path, ok := bytes.Cut(record, []byte{'\t'})
		if !ok {
			continue
		}
		fields := bytes.Fields(meta)
		if len(fields) < 3 || len(fields[2]) != 1 || fields[2][0] != '0' {
			continue
		}
		entries = append(entries, Entry{
			Path: string(path),
			Kind: Kind(fields[0]),
		})
	}
	slices.SortFunc(entries, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	return entries
}

func parseNul(raw []byte) []string {
	var paths []string
	for record := range bytes.SplitSeq(raw, []byte{0}) {
		if len(record) != 0 {
			paths = append(paths, string(record))
		}
	}
	return paths
}
