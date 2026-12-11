package install

import (
	"fmt"
	"sort"
	"strings"
)

// seamGroup is one target file's seam changes in write order.
type seamGroup struct {
	target  string
	changes []change
}

// groupSeams groups seam changes by target file, keeping the change order of
// the plan inside each group. Multiple wire-params changes of one target merge
// into a single change, so one signature carries every component's parameter
// instead of a later fragment overwriting an earlier one.
func groupSeams(entries []change) []seamGroup {
	order := []string{}
	index := map[string]int{}
	for _, entry := range entries {
		if entry.kind != changeSeam {
			continue
		}
		if _, ok := index[entry.Target]; !ok {
			index[entry.Target] = len(order)
			order = append(order, entry.Target)
		}
	}
	groups := make([]seamGroup, len(order))
	for i, target := range order {
		groups[i] = seamGroup{target: target}
	}
	byTarget := map[string]*seamGroup{}
	for i := range groups {
		byTarget[groups[i].target] = &groups[i]
	}
	for _, entry := range entries {
		if entry.kind != changeSeam {
			continue
		}
		if entry.SeamMarker == "wire-params" {
			byTarget[entry.Target].changes = append(byTarget[entry.Target].changes, mergeWireParams(byTarget[entry.Target].changes, entry))
			continue
		}
		byTarget[entry.Target].changes = append(byTarget[entry.Target].changes, entry)
	}
	return groups
}

// mergeWireParams folds one more wire-params change into the group's existing
// wire-params change, or returns the bare entry when the group has none yet.
func mergeWireParams(changes []change, entry change) change {
	for i := range changes {
		if changes[i].SeamMarker == "wire-params" {
			changes[i].Fragment += "\n" + strings.TrimSpace(entry.Fragment)
			return changes[i]
		}
	}
	return entry
}

// renderSeams folds one target's seam fragments into its current content.
// In legacy mode (--adopt on a pre-component project) a target without the
// seam marker is left untouched: v1 files predate the seam protocol, and adopt
// registers their existing content instead of rewriting it.
// Per-marker semantics:
//   - data-fields / data-params / data-close / providers: the fragment is the
//     complete replacement of the declaration unit following the marker;
//   - wire-params: the fragment replaces the signature only, its body stays;
//   - data-init / conf-imports / conf-fields: the fragment lines are
//     inserted right after the marker;
//   - config-data: the fragment is a YAML block inserted after the marker,
//     or appended when the marker is absent (creating the data root key);
//     an existing marker-less root key is an error unless legacy;
//   - composition-root: the wireApp invocation line is replaced, the call
//     line IS the seam;
//   - fragments may carry `kratos-kit:import <path>` lines: the writer adds
//     those imports to the target's import block.
func renderSeams(target string, content string, changes []change, legacy bool) (string, error) {
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")

	// applied collects the fragments actually folded in, so legacy skips do
	// not leak their import directives into the target.
	applied := make([]change, 0, len(changes))
	for _, change := range changes {
		marker := "kratos-kit:" + change.SeamMarker
		switch change.SeamMarker {
		case "composition-root":
			// The composition root rewrites the wireApp invocation rather
			// than attaching to a marker: the call line IS the seam. A
			// pre-component app has no seam to extend, so adopt leaves its
			// hand-written main.go alone.
			if legacy {
				continue
			}
			replaced := false
			for i, line := range lines {
				if strings.Contains(line, "wireApp(") {
					lines = replaceLine(lines, i, change.Fragment)
					replaced = true
					break
				}
			}
			if !replaced {
				if legacy {
					continue
				}
				return "", fmt.Errorf("seam %s is absent from %s", marker, target)
			}
		case "config-data":
			index := indexOfMarker(lines, change.SeamMarker)
			rootKey, err := configDataRootKey(change.Fragment)
			if err != nil {
				return "", fmt.Errorf("seam %s in %s: %v", marker, target, err)
			}
			if index < 0 {
				if strings.Contains(content, rootKey+":") {
					if legacy {
						continue
					}
					return "", fmt.Errorf("seam %s of %s: a %s root key already exists but the marker does not; hand-edited config is not rewritten", marker, target, rootKey)
				}
				lines = append(lines, "", "# "+marker, rootKey+":")
				lines = append(lines, fragmentLines(change.Fragment)...)
				continue
			}
			if fragmentLines(change.Fragment) == nil {
				continue
			}
			lines = insertAfter(lines, index, change.Fragment)
		case "data-fields", "data-params", "data-close", "providers":
			index := indexOfMarker(lines, change.SeamMarker)
			if index < 0 {
				if legacy {
					continue
				}
				return "", fmt.Errorf("seam %s is absent from %s", marker, target)
			}
			end, err := declEnd(lines, index+1)
			if err != nil {
				return "", fmt.Errorf("seam %s in %s: %v", marker, target, err)
			}
			next := make([]string, 0, len(lines)+len(fragmentLines(change.Fragment)))
			next = append(next, lines[:index+1]...)
			next = append(next, fragmentLines(change.Fragment)...)
			next = append(next, lines[end:]...)
			lines = next
		case "wire-params":
			index := indexOfMarker(lines, change.SeamMarker)
			if index < 0 {
				if legacy {
					continue
				}
				return "", fmt.Errorf("seam %s is absent from %s", marker, target)
			}
			end, err := unitEnd(lines, index+1)
			if err != nil {
				return "", fmt.Errorf("seam %s in %s: %v", marker, target, err)
			}
			next := make([]string, 0, len(lines)+len(fragmentLines(change.Fragment)))
			next = append(next, lines[:index+1]...)
			next = append(next, fragmentLines(change.Fragment)...)
			next = append(next, lines[end:]...)
			lines = next
		default:
			index := indexOfMarker(lines, change.SeamMarker)
			if index < 0 {
				if legacy {
					continue
				}
				return "", fmt.Errorf("seam %s is absent from %s", marker, target)
			}
			lines = insertAfter(lines, index, change.Fragment)
		}
		applied = append(applied, change)
	}
	if strings.HasSuffix(target, ".go") {
		lines = mergeImports(lines, fragmentImports(applied))
	}
	return strings.Join(lines, "\n") + "\n", nil
}

// fragmentImports collects the kratos-kit:import directives of a group from
// the raw fragments (fragmentLines would drop them).
func fragmentImports(changes []change) map[string]bool {
	imports := map[string]bool{}
	for _, change := range changes {
		for _, line := range strings.Split(change.Fragment, "\n") {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "// ")), "kratos-kit:import "); ok {
				imports[rest] = true
			}
		}
	}
	return imports
}

// indexOfMarker finds the line carrying a kratos-kit marker, or -1.
func indexOfMarker(lines []string, marker string) int {
	comment := "kratos-kit:" + marker
	for i, line := range lines {
		if strings.Contains(line, comment) {
			return i
		}
	}
	return -1
}

// insertAfter inserts fragment lines right after the anchor index.
func insertAfter(lines []string, anchor int, fragment string) []string {
	parts := fragmentLines(fragment)
	out := make([]string, 0, len(lines)+len(parts))
	out = append(out, lines[:anchor+1]...)
	out = append(out, parts...)
	out = append(out, lines[anchor+1:]...)
	return out
}

// replaceLine swaps one line for the fragment lines.
func replaceLine(lines []string, index int, fragment string) []string {
	next := make([]string, 0, len(lines)+len(fragmentLines(fragment))-1)
	next = append(next, lines[:index]...)
	next = append(next, fragmentLines(fragment)...)
	next = append(next, lines[index+1:]...)
	return next
}

// fragmentLines splits a rendered fragment into its lines, dropping the
// kratos-kit:import and kratos-kit:config-data-root directives the writer
// processes itself.
func fragmentLines(fragment string) []string {
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(fragment, "\n"), "\n") {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "// "))
		if strings.HasPrefix(trimmed, "kratos-kit:import ") || strings.HasPrefix(trimmed, "kratos-kit:config-data-root ") {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// configDataRootKey reads the optional `// kratos-kit:config-data-root <key>`
// directive of a config-data fragment: when the fragment creates the root key
// itself (a marker-less config.yaml), the directive names it, defaulting to
// "data" for fragments that only carry entries for an existing root key.
func configDataRootKey(fragment string) (string, error) {
	for _, line := range strings.Split(fragment, "\n") {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "// "))
		rest, ok := strings.CutPrefix(trimmed, "kratos-kit:config-data-root ")
		if !ok {
			continue
		}
		key := strings.TrimSpace(rest)
		if key == "" || strings.ContainsAny(key, ": \t") {
			return "", fmt.Errorf("config-data-root directive needs one root key name")
		}
		return key, nil
	}
	return "data", nil
}

// sortedKeys returns the map keys sorted.
func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// declEnd returns the exclusive end index of a whole declaration starting
// at start: the signature closes by paren matching, then the body closes by
// brace matching, so a replaced fragment removes the old declaration
// completely instead of leaving its body behind.
func declEnd(lines []string, start int) (int, error) {
	end, err := unitEnd(lines, start)
	if err != nil {
		return 0, err
	}
	if end <= start {
		return end, nil
	}
	depth := 0
	for i := end - 1; i < len(lines); i++ {
		for _, r := range lines[i] {
			switch r {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return i + 1, nil
				}
			}
		}
	}
	return 0, fmt.Errorf("declaration starting at line %d does not close", start+1)
}

// unitEnd returns the exclusive end index of the declaration signature
// starting at start, by paren matching. It reports an error when the
// signature never closes.
func unitEnd(lines []string, start int) (int, error) {
	depth := 0
	open := false
	for i := start; i < len(lines); i++ {
		for _, r := range lines[i] {
			switch r {
			case '(', '{':
				depth++
				open = true
			case ')', '}':
				depth--
				if depth == 0 && open {
					return i + 1, nil
				}
			}
		}
	}
	if open {
		return 0, fmt.Errorf("declaration starting at line %d does not close", start+1)
	}
	return start, nil
}
