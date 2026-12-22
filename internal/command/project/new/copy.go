package new

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dxinli/kratos-kit/internal/layout"
)

// copyEntries writes every entry to the target and returns the number of text
// files whose content was rewritten. Symlinks are recreated without following
// them and binary content is copied byte-for-byte.
func copyEntries(layoutRoot, target string, entries []layout.Entry, rewriter *identityRewriter, skipExisting bool) (int, error) {
	rewritten := 0
	// Most entries share parent directories; create each directory once
	// instead of issuing a stat/mkdir walk for every file.
	ensuredDirs := make(map[string]struct{}, 16)
	for _, entry := range entries {
		src := filepath.Join(layoutRoot, filepath.FromSlash(entry.Path))
		dst := filepath.Join(target, filepath.FromSlash(entry.Path))
		if skipExisting {
			if _, err := os.Lstat(dst); err == nil {
				continue
			} else if !os.IsNotExist(err) {
				return rewritten, fmt.Errorf("inspect %s: %v", entry.Path, err)
			}
		}
		dir := filepath.Dir(dst)
		if _, ok := ensuredDirs[dir]; !ok {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return rewritten, fmt.Errorf("create directory for %s: %v", entry.Path, err)
			}
			ensuredDirs[dir] = struct{}{}
		}
		if entry.Kind.Symlink() {
			linkTarget, err := os.Readlink(src)
			if err != nil {
				return rewritten, fmt.Errorf("read symlink %s: %v", entry.Path, err)
			}
			if err := os.Symlink(linkTarget, dst); err != nil {
				return rewritten, fmt.Errorf("create symlink %s: %v", entry.Path, err)
			}
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return rewritten, fmt.Errorf("read %s: %v", entry.Path, err)
		}
		if rewriter != nil && !isBinaryContent(data) {
			rewrittenData, changed := rewriter.rewrite(data)
			data = rewrittenData
			if changed {
				rewritten++
			}
		}
		perm := os.FileMode(0o644)
		if entry.Kind.Executable() {
			perm = 0o755
		}
		if err := os.WriteFile(dst, data, perm); err != nil {
			return rewritten, fmt.Errorf("write %s: %v", entry.Path, err)
		}
		if entry.Kind.Executable() {
			if err := os.Chmod(dst, 0o755); err != nil {
				return rewritten, fmt.Errorf("set executable mode on %s: %v", entry.Path, err)
			}
		}
	}
	return rewritten, nil
}
