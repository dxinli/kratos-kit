package layout

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/gitsource"
)

//go:generate go run ./genlayout

// builtinArchive is a deterministic tar.gz snapshot of the repository layout/
// directory. layout/ has its own go.mod, so the main module cannot embed its
// files directly; the archive keeps the template available to an installed
// kratos-kit binary without a repository checkout.
//
//go:embed builtin.tar.gz
var builtinArchive []byte

// ResolveBuiltin extracts the embedded layout into a temporary directory and
// returns a Source backed by it. Callers must invoke Cleanup when done.
func ResolveBuiltin() (*Source, error) {
	tmp, err := os.MkdirTemp("", "kratos-kit-layout-builtin-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary directory for built-in layout: %v", err)
	}
	cleanup := func() error { return os.RemoveAll(tmp) }
	if err := extractBuiltin(tmp); err != nil {
		_ = cleanup()
		return nil, err
	}
	return &Source{root: gitsource.CanonicalPath(tmp), builtin: true, cleanup: cleanup}, nil
}

// extractBuiltin unpacks builtinArchive into root, preserving regular file
// modes and symlinks while rejecting paths that escape root.
func extractBuiltin(root string) error {
	gz, err := gzip.NewReader(bytes.NewReader(builtinArchive))
	if err != nil {
		return fmt.Errorf("read built-in layout archive: %v", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)

	// Archive entries mostly arrive file by file, so remember the directories
	// already created instead of recreating each parent for every entry.
	ensuredDirs := map[string]struct{}{root: {}}
	ensureParent := func(dir, name string) error {
		if _, ok := ensuredDirs[dir]; ok {
			return nil
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create directory for %s: %v", name, err)
		}
		ensuredDirs[dir] = struct{}{}
		return nil
	}
	// One copy buffer serves every file, so extraction does not allocate a
	// fresh 32 KiB buffer per archive entry.
	buf := make([]byte, 32*1024)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read built-in layout archive: %v", err)
		}
		rel := filepath.FromSlash(hdr.Name)
		if filepath.IsAbs(rel) || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
			return fmt.Errorf("built-in layout archive has unsafe path %q", hdr.Name)
		}
		dst := filepath.Join(root, rel)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if _, ok := ensuredDirs[dst]; ok {
				continue
			}
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return fmt.Errorf("create %s: %v", hdr.Name, err)
			}
			ensuredDirs[dst] = struct{}{}
		case tar.TypeSymlink:
			if err := ensureParent(filepath.Dir(dst), hdr.Name); err != nil {
				return err
			}
			if err := os.Symlink(hdr.Linkname, dst); err != nil {
				return fmt.Errorf("create symlink %s: %v", hdr.Name, err)
			}
		case tar.TypeReg:
			if err := ensureParent(filepath.Dir(dst), hdr.Name); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return fmt.Errorf("write %s: %v", hdr.Name, err)
			}
			if _, err := io.CopyBuffer(f, tr, buf); err != nil {
				_ = f.Close()
				return fmt.Errorf("write %s: %v", hdr.Name, err)
			}
			if err := f.Close(); err != nil {
				return fmt.Errorf("write %s: %v", hdr.Name, err)
			}
		default:
			return fmt.Errorf("built-in layout archive has unsupported entry %q", hdr.Name)
		}
	}
}

// builtinEntries walks an extracted built-in layout tree. Unlike a git work
// tree, every extracted file is part of the template.
func (s *Source) builtinEntries(exclude func(string) bool) ([]Entry, []string, error) {
	prefix := s.root + string(filepath.Separator)
	var entries []Entry
	err := filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel := filepath.ToSlash(strings.TrimPrefix(p, prefix))
		if exclude != nil && exclude(rel) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			entries = append(entries, Entry{Path: rel, Kind: KindSymlink})
		case info.Mode().Perm()&0o111 != 0:
			entries = append(entries, Entry{Path: rel, Kind: KindExecutable})
		default:
			entries = append(entries, Entry{Path: rel, Kind: KindRegular})
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("walk built-in layout: %v", err)
	}
	slices.SortFunc(entries, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	return entries, nil, nil
}
