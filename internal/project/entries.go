package project

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dxinli/kratos-kit/internal/meta"
)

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

// isExcluded reports whether a layout-relative path is dropped from the
// generated skeleton: generated output, application and API examples, Compose
// service fragments, embedded app templates, protobuf/TypeScript/OpenAPI
// artefacts, local build directories, and the layout's own registry (new
// always writes its own kratos-kit.toml).
func isExcluded(path string) bool {
	for _, prefix := range []string{
		".git/",
		"_output/",
		".tmp/",
		"app/",
		"api/",
		"deploy/compose/services/",
		"tools/kratos-kit/templates/",
		"clients/packages/types/src/gen/",
		meta.FileName,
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
