package new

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

// validateOrchestratedTarget enforces the orchestration target state. In
// addition to an absent/empty target or one holding only .git, preset or
// blueprint runs accept pre-seeded consumer inputs: blueprint.toml and
// docs/adr/*.md (with only the docs/ and docs/adr/ directories they need).
// Every other entry fails with project_not_empty without touching the target.
func validateOrchestratedTarget(target, layoutRoot string, allowPreseed bool) error {
	if isWithin(layoutRoot, target) {
		return &runError{Code: "invalid_target", Message: fmt.Sprintf("target directory %s is inside the layout %s", target, layoutRoot)}
	}
	info, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &runError{Code: "invalid_target", Message: fmt.Sprintf("inspect target directory %s: %v", target, err), Err: err}
	}
	if !info.IsDir() {
		return &runError{Code: "invalid_target", Message: fmt.Sprintf("target %s is not a directory", target)}
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return &runError{Code: "invalid_target", Message: fmt.Sprintf("read target directory %s: %v", target, err), Err: err}
	}
	var unexpected []string
	for _, entry := range entries {
		switch entry.Name() {
		case ".git":
			continue
		case "blueprint.toml":
			if allowPreseed && !entry.IsDir() {
				continue
			}
			unexpected = append(unexpected, entry.Name())
		case "docs":
			if allowPreseed && entry.IsDir() {
				extra, err := unexpectedDocsContent(filepath.Join(target, "docs"))
				if err != nil {
					return &runError{Code: "invalid_target", Message: fmt.Sprintf("read target directory %s: %v", filepath.Join(target, "docs"), err), Err: err}
				}
				unexpected = append(unexpected, extra...)
				continue
			}
			unexpected = append(unexpected, entry.Name())
		default:
			unexpected = append(unexpected, entry.Name())
		}
	}
	if len(unexpected) != 0 {
		return &runError{
			Code:    "project_not_empty",
			Message: fmt.Sprintf("target directory %s is not empty; found %s; use --resume only to continue an existing project", target, strings.Join(unexpected, ", ")),
		}
	}
	return nil
}

// unexpectedDocsContent lists entries under a pre-seeded docs directory that
// are not the allowed docs/adr/*.md consumer inputs.
func unexpectedDocsContent(docsDir string) ([]string, error) {
	entries, err := os.ReadDir(docsDir)
	if err != nil {
		return nil, err
	}
	var unexpected []string
	for _, entry := range entries {
		if entry.Name() != "adr" || !entry.IsDir() {
			unexpected = append(unexpected, "docs/"+entry.Name())
			continue
		}
		adrEntries, err := os.ReadDir(filepath.Join(docsDir, "adr"))
		if err != nil {
			return nil, err
		}
		for _, adr := range adrEntries {
			if adr.IsDir() || !strings.HasSuffix(adr.Name(), ".md") {
				unexpected = append(unexpected, "docs/adr/"+adr.Name())
			}
		}
	}
	return unexpected, nil
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func isWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
