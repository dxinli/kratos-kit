package adr

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Entry is one ADR file resolved from an Index. ID, Title and Status are empty
// when the file has no frontmatter or invalid frontmatter; such free-form files
// still resolve by filename.
type Entry struct {
	File   string
	ID     string
	Title  string
	Status string
}

// Index is a read-only, sorted view of the Markdown files in an ADR directory.
// Frontmatter metadata is parsed lazily and cached.
type Index struct {
	Dir       string
	available bool
	names     []string
	meta      map[string]Entry
}

// LoadIndex scans dir for Markdown ADR files. A missing or unreadable
// directory yields an unavailable, empty index.
func LoadIndex(dir string) Index {
	idx := Index{Dir: dir, meta: map[string]Entry{}}
	if dir == "" {
		return idx
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return idx
	}
	idx.available = true
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		idx.names = append(idx.names, entry.Name())
	}
	slices.Sort(idx.names)
	return idx
}

// Available reports whether the ADR directory could be read.
func (idx Index) Available() bool { return idx.available }

// Names returns the sorted Markdown file names in the directory.
func (idx Index) Names() []string { return slices.Clone(idx.names) }

// MatchReference reports whether an ADR file name satisfies a reference. A
// reference matches when its stem equals the file stem, or when it is a bare
// 4-digit ADR ID and the file stem continues with '-' or '_' (for example
// "0001" matches "0001-arch.md"). A reference with a slug matches only the
// exact stem so validation and documentation links agree.
func MatchReference(name, ref string) bool {
	if ref == "" {
		return false
	}
	stem := strings.TrimSuffix(filepath.Base(name), ".md")
	if stem == ref {
		return true
	}
	if !idRE.MatchString(ref) || !strings.HasPrefix(stem, ref) {
		return false
	}
	rest := stem[len(ref):]
	return strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "_")
}

// Find returns the first matching file name in sorted order.
func (idx Index) Find(ref string) (string, bool) {
	for _, name := range idx.names {
		if MatchReference(name, ref) {
			return name, true
		}
	}
	return "", false
}

// Contains reports whether any file in the index matches ref.
func (idx Index) Contains(ref string) bool {
	_, ok := idx.Find(ref)
	return ok
}

// Resolve returns the first matching file and its parsed frontmatter metadata
// when the frontmatter is valid. Free-form or invalid-frontmatter files still
// resolve with only File populated.
func (idx Index) Resolve(ref string) (Entry, bool) {
	name, ok := idx.Find(ref)
	if !ok {
		return Entry{}, false
	}
	if cached, ok := idx.meta[name]; ok {
		return cached, true
	}
	entry := Entry{File: name}
	record, has, errs, err := ParseFile(filepath.Join(idx.Dir, name))
	if err == nil && has && len(errs) == 0 {
		entry.ID = record.ID
		entry.Title = record.Title
		entry.Status = record.Status
	}
	if idx.meta != nil {
		idx.meta[name] = entry
	}
	return entry, true
}
