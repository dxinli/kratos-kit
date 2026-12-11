package project

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// validateTarget rejects a target inside the layout, a non-directory target,
// and a directory holding anything other than an existing .git. A missing
// target is allowed and will be created later.
func validateTarget(target, layoutRoot string) error {
	if isWithin(layoutRoot, target) {
		return fmt.Errorf("target directory %s is inside the layout %s", target, layoutRoot)
	}
	info, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("inspect target directory %s: %v", target, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("target %s is not a directory", target)
	}
	dirEntries, err := os.ReadDir(target)
	if err != nil {
		return fmt.Errorf("read target directory %s: %v", target, err)
	}
	var unexpected []string
	for _, entry := range dirEntries {
		if entry.Name() != ".git" {
			unexpected = append(unexpected, entry.Name())
		}
	}
	if len(unexpected) != 0 {
		return fmt.Errorf("target directory %s is not empty; found %s", target, strings.Join(unexpected, ", "))
	}
	return nil
}

func isWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
