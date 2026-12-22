// Package rewrite holds the text and source-rewrite primitives shared by the
// data and API generators: the planned-change record, deterministic ordering,
// top-level comma splitting and project-relative existence checks.
package rewrite

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Change is one planned file write, in the run's write order.
type Change struct {
	// Path is the project-relative slash path of the file.
	Path string
	// Content is the file's full new content.
	Content string
	// Create reports whether the file did not exist before this run.
	Create bool
	// Kind classifies the write for the --dry-run report.
	Kind string
}

// SortChanges orders a plan deterministically for reporting and writing.
func SortChanges(changes []Change) {
	slices.SortStableFunc(changes, func(a, b Change) int { return strings.Compare(a.Path, b.Path) })
}

// FileExists reports whether a project-relative slash path exists.
func FileExists(root, path string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
	return err == nil
}

// SplitTopLevelArgs splits wire.NewSet arguments at top-level commas.
func SplitTopLevelArgs(entries string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(entries); i++ {
		switch entries[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(entries[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(entries[start:]))
	return out
}
