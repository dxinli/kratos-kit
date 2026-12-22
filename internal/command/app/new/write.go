package new

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/dxinli/kratos-kit/internal/tool"
)

// workspaceWriter writes a plan under a project root, tracking exactly which
// files and directories it created so rollback can remove them without touching
// pre-existing content. It is reused when a compile-artifact runner fails.
type workspaceWriter struct {
	root         string
	createdFiles []string
	createdDirs  []string
	ensuredDirs  map[string]struct{}
}

func newWorkspaceWriter(root string) *workspaceWriter {
	return &workspaceWriter{root: root, ensuredDirs: make(map[string]struct{}, 16)}
}

// writePlan writes the plan's files in sorted order.
func (w *workspaceWriter) writePlan(plan *outputPlan) error {
	for _, file := range plan.files {
		if err := w.writeFile(file); err != nil {
			return err
		}
	}
	return nil
}

// ensureDir creates rel and any missing ancestors, recording only the
// directories that did not exist before this run.
func (w *workspaceWriter) ensureDir(rel string) error {
	target := filepath.Join(w.root, filepath.FromSlash(rel))
	if _, ok := w.ensuredDirs[target]; ok {
		return nil
	}

	var missing []string
	for dir := target; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(dir); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("stat %s: %v", dir, err)
		}
		missing = append(missing, dir)
		if dir == w.root || filepath.Dir(dir) == dir {
			break
		}
	}
	// Record before creating so a partially-created directory chain is also
	// eligible for rollback. missing is deepest-first; record outermost-first so
	// rollback can reverse it.
	for _, dir := range slices.Backward(missing) {
		w.createdDirs = append(w.createdDirs, dir)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %v", rel, err)
	}
	w.ensuredDirs[target] = struct{}{}
	return nil
}

// writeFile creates rel exclusively, so it can never overwrite pre-existing
// content, and records the file before writing so a partial write is removed.
func (w *workspaceWriter) writeFile(file outputFile) error {
	if err := w.ensureDir(path.Dir(file.path)); err != nil {
		return err
	}
	target := filepath.Join(w.root, filepath.FromSlash(file.path))
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("create %s: %v", file.path, err)
	}
	w.createdFiles = append(w.createdFiles, target)
	if _, err := f.Write(file.data); err != nil {
		_ = f.Close()
		return fmt.Errorf("write %s: %v", file.path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %v", file.path, err)
	}
	return nil
}

// rollbackRun removes a whole failed run: the app directory and API directory
// are removed recursively because the run's preflight guaranteed neither
// existed, so everything below them (including compile artifacts the runner
// wrote) belongs to this run. The writer then removes the remaining tracked
// files and prunes empty parent directories.
func (w *workspaceWriter) rollbackRun(req tool.Request) {
	w.removeTree(req.AppDir)
	w.removeTree(path.Dir(req.APIPath))
	w.rollback()
}

// removeTree removes rel and everything below it under the project root.
func (w *workspaceWriter) removeTree(rel string) {
	_ = os.RemoveAll(filepath.Join(w.root, filepath.FromSlash(rel)))
}

// rollback removes every file and directory this writer created. Files are
// removed first so the recorded directories are empty when removed; a directory
// that somehow still has content is left alone.
func (w *workspaceWriter) rollback() {
	for _, path := range slices.Backward(w.createdFiles) {
		_ = os.Remove(path)
	}
	for _, path := range slices.Backward(w.createdDirs) {
		_ = os.Remove(path)
	}
	w.createdFiles = nil
	w.createdDirs = nil
	clear(w.ensuredDirs)
}
