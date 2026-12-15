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
	"sort"
	"strings"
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
	return &Source{root: canonicalPath(tmp), builtin: true, cleanup: cleanup}, nil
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
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return fmt.Errorf("create %s: %v", hdr.Name, err)
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return fmt.Errorf("create directory for %s: %v", hdr.Name, err)
			}
			if err := os.Symlink(hdr.Linkname, dst); err != nil {
				return fmt.Errorf("create symlink %s: %v", hdr.Name, err)
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return fmt.Errorf("create directory for %s: %v", hdr.Name, err)
			}
			mode := os.FileMode(hdr.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return fmt.Errorf("write %s: %v", hdr.Name, err)
			}
			if _, err := io.Copy(f, tr); err != nil {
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
	var entries []Entry
	err := filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(s.root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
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
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil, nil
}
