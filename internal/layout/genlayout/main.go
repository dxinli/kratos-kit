// Command genlayout packs the repository layout directory into the embedded
// archive used when project new / project init run without an explicit
// --layout. The layout directory is its own Go module, so the main module
// cannot embed its files directly; this archive is the embeddable snapshot.
// Run `go generate ./internal/layout` after changing layout/.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	sourceDir  = "../../layout"
	archiveRel = "builtin.tar.gz"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	var buf bytes.Buffer
	if err := writeArchive(sourceDir, &buf); err != nil {
		return err
	}
	if err := os.WriteFile(archiveRel, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", archiveRel, err)
	}
	return nil
}

// writeArchive walks root and writes a deterministic gzip-compressed tar of
// every regular file and symlink, skipping VCS and build-output directories.
func writeArchive(root string, out *bytes.Buffer) error {
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)

	walkErr := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "_output", ".tmp":
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr := &tar.Header{
			Name:    rel,
			ModTime: time.Unix(0, 0),
			Mode:    0o644,
			Format:  tar.FormatPAX,
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			hdr.Typeflag = tar.TypeSymlink
			hdr.Linkname = link
			hdr.Mode = 0o777
			return tw.WriteHeader(hdr)
		}
		hdr.Typeflag = tar.TypeReg
		if info.Mode().Perm()&0o111 != 0 {
			hdr.Mode = 0o755
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		hdr.Size = int64(len(data))
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err = tw.Write(data)
		return err
	})
	if walkErr != nil {
		_ = tw.Close()
		_ = gz.Close()
		return walkErr
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return err
	}
	return gz.Close()
}
