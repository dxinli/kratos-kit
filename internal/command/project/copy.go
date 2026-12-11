package project

import (
	"fmt"
	"os"
	"path/filepath"
)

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
