// Package snapshot captures project files before a command writes them, so a
// failed run can restore the tree it started from. A command's own change list
// does not name every file it touches — buf, wire, sqlc and go mod tidy
// rewrite compile artifacts and go.sum in place — so the pre-run tree, not the
// change list, is the rollback authority.
package snapshot

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Snapshot is a pre-run capture of some directories and named files.
type Snapshot struct {
	root       string
	rootPrefix string
	dirs       []string
	files      []string
	entries    map[string]entry
}

// entry is one recorded file: its bytes and permission bits, or, for a
// symlink, its target.
type entry struct {
	data []byte
	mode fs.FileMode
	link string
}

// Take records every file under dirs and each named file, keyed by
// project-relative slash path. Missing paths are ignored, so callers take the
// snapshot before creating anything.
func Take(root string, dirs, files []string) *Snapshot {
	s := &Snapshot{
		root:       root,
		rootPrefix: root + string(filepath.Separator),
		dirs:       append([]string(nil), dirs...),
		files:      append([]string(nil), files...),
		entries:    map[string]entry{},
	}
	for _, dir := range dirs {
		_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			s.record(path)
			return nil
		})
	}
	for _, rel := range files {
		s.record(filepath.Join(root, filepath.FromSlash(rel)))
	}
	return s
}

// record captures one existing file or symlink; missing paths are skipped.
func (s *Snapshot) record(path string) {
	info, err := os.Lstat(path)
	if err != nil || info.IsDir() {
		return
	}
	e := entry{mode: info.Mode().Perm()}
	if info.Mode()&fs.ModeSymlink != 0 {
		e.link, err = os.Readlink(path)
		if err != nil {
			return
		}
	} else {
		e.data, err = os.ReadFile(path)
		if err != nil {
			return
		}
	}
	s.entries[s.rel(path)] = e
}

// Has reports whether rel (project-relative slash path) existed when the
// snapshot was taken.
func (s *Snapshot) Has(rel string) bool {
	if s == nil {
		return false
	}
	_, ok := s.entries[rel]
	return ok
}

// Content returns the recorded original bytes of rel and whether it existed
// when the snapshot was taken.
func (s *Snapshot) Content(rel string) ([]byte, bool) {
	if s == nil {
		return nil, false
	}
	e, ok := s.entries[rel]
	return e.data, ok
}

// Restore returns the tree to the snapshot: recorded files get their original
// content and mode, files created since the snapshot are removed, and
// directories the run emptied are pruned. Every failure is reported, but a
// failure on one path does not stop the rest of the restoration.
func (s *Snapshot) Restore() error {
	if s == nil {
		return nil
	}
	var errs []error
	for rel, e := range s.entries {
		if err := s.restore(rel, e); err != nil {
			errs = append(errs, err)
		}
	}
	for _, dir := range s.dirs {
		full := filepath.Join(s.root, filepath.FromSlash(dir))
		var remove []string
		_ = filepath.WalkDir(full, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if _, ok := s.entries[s.rel(path)]; !ok {
				remove = append(remove, path)
			}
			return nil
		})
		for _, path := range remove {
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, fmt.Errorf("remove %s: %w", s.rel(path), err))
			}
		}
		pruneEmptyDirs(full)
	}
	for _, rel := range s.files {
		if s.Has(rel) {
			continue
		}
		if err := os.Remove(filepath.Join(s.root, filepath.FromSlash(rel))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("remove %s: %w", rel, err))
		}
	}
	return errors.Join(errs...)
}

// restore rewrites one recorded path, recreating a symlink when that is what
// was recorded.
func (s *Snapshot) restore(rel string, e entry) error {
	path := filepath.Join(s.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("restore %s: %w", rel, err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("restore %s: %w", rel, err)
	}
	if e.link != "" {
		if err := os.Symlink(e.link, path); err != nil {
			return fmt.Errorf("restore %s: %w", rel, err)
		}
		return nil
	}
	if err := os.WriteFile(path, e.data, e.mode); err != nil {
		return fmt.Errorf("restore %s: %w", rel, err)
	}
	if err := os.Chmod(path, e.mode); err != nil {
		return fmt.Errorf("restore %s: %w", rel, err)
	}
	return nil
}

// rel turns an absolute path into the project-relative slash path used as the
// snapshot key.
func (s *Snapshot) rel(path string) string {
	return filepath.ToSlash(strings.TrimPrefix(path, s.rootPrefix))
}

// pruneEmptyDirs removes directories below dir that are now empty, deepest
// first.
func pruneEmptyDirs(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		dirs = append(dirs, path)
		return nil
	})
	slices.Sort(dirs)
	for _, dir := range slices.Backward(dirs) {
		if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
			_ = os.Remove(dir)
		}
	}
}
