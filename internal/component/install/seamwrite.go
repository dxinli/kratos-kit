package install

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// seamGroup is one target file's seam changes in write order.
type seamGroup struct {
	target  string
	changes []change
}

// groupSeams groups seam changes by target file, keeping the change order of
// the plan inside each group. Every seam is additive now, so no two changes of
// one target need merging: the writer folds them in one after another and
// skips any fragment already present.
func groupSeams(entries []change) []seamGroup {
	groups := []seamGroup{}
	index := map[string]int{}
	for _, entry := range entries {
		if entry.kind != changeSeam {
			continue
		}
		i, ok := index[entry.Target]
		if !ok {
			i = len(groups)
			index[entry.Target] = i
			groups = append(groups, seamGroup{target: entry.Target})
		}
		groups[i].changes = append(groups[i].changes, entry)
	}
	return groups
}

// renderSeams folds one target's seam fragments into its current content.
// Every marker documented in GLOSSARY is additive: the fragment lines are
// inserted right after the marker line, inside the construct the marker lives
// in. That keeps two components composing on one target (postgres + redis add
// two struct fields, two init blocks, one shared cfg parameter).
//
// In legacy mode (--adopt on a pre-component project) a target without the
// seam marker is left untouched: v1 files predate the seam protocol, and adopt
// registers their existing content instead of rewriting it.
//
// config-data is the exception that still creates its target root: when the
// component's root key (data by default, clients via the config-data-root
// directive) does not exist, the writer appends the root key and a marker
// inside it, then the fragment lines. An existing root key without the marker
// is hand-edited config and is an error unless legacy.
//
// Fragments may carry `kratos-kit:import <path>` lines: the writer adds those
// imports to the target's import block for every fragment that is applied
// (newly inserted or already present).
//
// A `kratos-kit:conf-messages` change is the on-demand creation of an empty
// shared message (`message <Name> { /* kratos-kit:<marker> */ }`): the message
// is inserted at the marker before any other change runs, so later fragments
// that insert at a marker inside the new message find it whatever order the
// plan lists the components in.
func renderSeams(target string, content string, changes []change, legacy bool) (string, error) {
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	for _, entry := range changes {
		if entry.SeamMarker == "conf-messages" {
			lines = insertMessage(lines, entry.Fragment)
		}
	}

	// applied collects the fragments that are present in the finished target,
	// so legacy skips do not leak their import directives into the target.
	applied := make([]change, 0, len(changes))
	for _, entry := range changes {
		marker := "kratos-kit:" + entry.SeamMarker
		if entry.SeamMarker == "config-data" {
			rootKey, err := configDataRootKey(entry.Fragment)
			if err != nil {
				return "", fmt.Errorf("seam %s in %s: %v", marker, target, err)
			}
			body := fragmentBodyLines(entry.Fragment)
			index, rootFound := configDataMarkerIndex(lines, rootKey)
			if index >= 0 {
				if len(body) > 0 && index == configRootIndex(lines, rootKey) {
					// The root key is an inline empty mapping (`clients: {}`)
					// and a fragment is about to add entries: expand it to a
					// block so the entries sit inside the root key.
					lines, index = expandConfigRoot(lines, index, rootKey, "kratos-kit:"+entry.SeamMarker)
				}
				if !fragmentAppliedLines(lines, entry.Fragment) {
					lines = insertLinesAfter(lines, index, body)
				}
				applied = append(applied, entry)
				continue
			}
			if rootFound {
				if legacy {
					continue
				}
				return "", fmt.Errorf("seam %s of %s: a %s root key already exists but the marker does not; hand-edited config is not rewritten", marker, target, rootKey)
			}
			if legacy {
				continue
			}
			if len(lines) == 1 && strings.TrimSpace(lines[0]) == "" {
				lines = nil
			}
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			if len(body) == 0 {
				// A body-less root (the grpc-client shell's `clients`) must
				// be a present empty mapping, not YAML null: a required
				// Clients message would fail validation on null.
				lines = append(lines, rootKey+": {}  # "+marker)
			} else {
				lines = append(lines, rootKey+":", "  # "+marker)
				lines = append(lines, body...)
			}
			applied = append(applied, entry)
			continue
		}

		if entry.SeamMarker == "conf-messages" {
			// The message was created above; it is applied iff its body is
			// in the target now.
			if fragmentAppliedLines(lines, entry.Fragment) {
				applied = append(applied, entry)
			}
			continue
		}

		if entry.SeamMarker == "bootstrap-data" {
			// The shared Bootstrap field is kit-owned: when an app written
			// before Data became required already carries the field, rewrite
			// it in place instead of appending a second field.
			if replaced, ok := replaceBootstrapData(lines, entry.Fragment); ok {
				lines = replaced
				applied = append(applied, entry)
				continue
			}
		}

		index := indexOfMarker(lines, entry.SeamMarker)
		if index < 0 {
			if legacy {
				continue
			}
			return "", fmt.Errorf("seam %s is absent from %s", marker, target)
		}
		if fragmentAppliedLines(lines, entry.Fragment) {
			// Already present: keep its import directives satisfied too.
			applied = append(applied, entry)
			continue
		}
		if entry.SeamMarker == "conf-helpers" {
			// A top-level method inserted right below the marker would merge
			// the marker comment into the method's doc comment (revive flags
			// "comment on exported method ..."). Keep a blank line so the doc
			// comment starts at the method name.
			parts := fragmentBodyLines(entry.Fragment)
			if len(parts) > 0 {
				parts = append([]string{""}, parts...)
			}
			lines = insertLinesAfter(lines, index, parts)
		} else {
			lines = insertAfter(lines, index, entry.Fragment)
		}
		applied = append(applied, entry)
	}
	if strings.HasSuffix(target, ".go") {
		lines = mergeImports(lines, fragmentImports(applied))
	}
	return strings.Join(lines, "\n") + "\n", nil
}

// replaceBootstrapData rewrites the shared Bootstrap Data field in place. The
// bootstrap-data marker is followed only by kit-owned comment lines and the
// field itself; replacing that run keeps an app written before Data became
// required upgradeable without appending a duplicate field.
func replaceBootstrapData(lines []string, fragment string) ([]string, bool) {
	marker := indexOfMarker(lines, "bootstrap-data")
	if marker < 0 {
		return lines, false
	}
	for i := marker + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}
		if !strings.HasPrefix(trimmed, "Data data =") {
			return lines, false
		}
		body := fragmentBodyLines(fragment)
		out := make([]string, 0, len(lines)-(i-marker)+len(body))
		out = append(out, lines[:marker+1]...)
		out = append(out, body...)
		out = append(out, lines[i+1:]...)
		return out, true
	}
	return lines, false
}

// insertMessage inserts a shared message fragment once, at the first
// kratos-kit:conf-messages marker past the Bootstrap message. The marker line
// stays above the message as its insertion anchor, and the fragment brings the
// inner conf-fields marker that component fields append to.
func insertMessage(lines []string, fragment string) []string {
	body := fragmentBodyLines(fragment)
	if len(body) == 0 || containsSequence(lines, body) {
		return lines
	}
	start := 0
	if bootstrap := indexOfMessage(lines, "Bootstrap"); bootstrap >= 0 {
		start = bootstrap
	}
	anchor := -1
	for i := start; i < len(lines); i++ {
		if strings.Contains(lines[i], "kratos-kit:conf-messages") {
			anchor = i
			break
		}
	}
	if anchor < 0 {
		return lines
	}
	out := make([]string, 0, len(lines)+len(body))
	out = append(out, lines[:anchor+1]...)
	out = append(out, body...)
	out = append(out, lines[anchor+1:]...)
	return out
}

// indexOfMessage finds the line declaring a top-level proto message, or -1.
func indexOfMessage(lines []string, name string) int {
	for i, line := range lines {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && fields[0] == "message" && strings.TrimSuffix(fields[1], "{") == name {
			return i
		}
	}
	return -1
}

// fragmentImports collects the kratos-kit:import directives of a group from
// the raw fragments (fragmentBodyLines would drop them).
func fragmentImports(changes []change) map[string]bool {
	imports := map[string]bool{}
	for _, change := range changes {
		for line := range strings.SplitSeq(change.Fragment, "\n") {
			if rest, ok := directiveValue(line, "kratos-kit:import "); ok {
				imports[rest] = true
			}
		}
	}
	return imports
}

// directiveValue reads one `// kratos-kit:<directive> <value>` line's value.
func directiveValue(line, prefix string) (string, bool) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "// "))
	rest, ok := strings.CutPrefix(trimmed, prefix)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// isDirectiveLine reports whether a line is a writer directive rather than
// fragment text.
func isDirectiveLine(line string) bool {
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "// "))
	return strings.HasPrefix(trimmed, "kratos-kit:import ") || strings.HasPrefix(trimmed, "kratos-kit:config-data-root ")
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
	return insertLinesAfter(lines, anchor, fragmentBodyLines(fragment))
}

// insertLinesAfter inserts already-split fragment lines right after the anchor.
func insertLinesAfter(lines []string, anchor int, parts []string) []string {
	out := make([]string, 0, len(lines)+len(parts))
	out = append(out, lines[:anchor+1]...)
	out = append(out, parts...)
	out = append(out, lines[anchor+1:]...)
	return out
}

// fragmentBodyLines splits a rendered fragment into the lines the writer
// inserts, dropping the kratos-kit:import and kratos-kit:config-data-root
// directives the writer processes itself and trimming surrounding blanks.
func fragmentBodyLines(fragment string) []string {
	raw := strings.Split(strings.TrimRight(fragment, "\n"), "\n")
	var lines []string
	for _, line := range raw {
		if isDirectiveLine(line) {
			continue
		}
		lines = append(lines, line)
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// fragmentApplied reports whether every non-directive, non-blank line of a
// fragment already appears in the target as a contiguous block.
func fragmentApplied(current, fragment string) bool {
	return fragmentAppliedLines(strings.Split(current, "\n"), fragment)
}

// fragmentAppliedLines is fragmentApplied over an already-split target, so a
// seam pass never joins and re-splits the file between fragments.
func fragmentAppliedLines(lines []string, fragment string) bool {
	var want []string
	for _, line := range fragmentBodyLines(fragment) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		want = append(want, normalizeLine(line))
	}
	if len(want) == 0 || len(want) > len(lines) {
		return false
	}
	for start := 0; start+len(want) <= len(lines); start++ {
		if normalizeLine(lines[start]) != want[0] {
			continue
		}
		matched := true
		for i := 1; i < len(want); i++ {
			if normalizeLine(lines[start+i]) != want[i] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// normalizeLine trims and collapses the whitespace of one line, so fragment
// lines and gofmt-ed target lines compare equal regardless of indentation.
func normalizeLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if simpleInternalSpacing(trimmed) {
		return trimmed
	}
	return strings.Join(strings.Fields(line), " ")
}

// simpleInternalSpacing reports whether trimmed contains no whitespace runs
// needing collapse; such a line is returned by normalizeLine without copying.
func simpleInternalSpacing(trimmed string) bool {
	space := false
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		switch {
		case c == ' ':
			if space {
				return false
			}
			space = true
		case c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r' || c >= utf8.RuneSelf:
			return false
		default:
			space = false
		}
	}
	return true
}

// containsSequence reports whether have contains want as a contiguous run.
func containsSequence(have, want []string) bool {
	if len(want) == 0 || len(want) > len(have) {
		return false
	}
	for start := 0; start+len(want) <= len(have); start++ {
		matched := true
		for i := range want {
			if have[start+i] != want[i] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// configDataRootKey reads the optional `// kratos-kit:config-data-root <key>`
// directive of a config-data fragment: when the fragment creates the root key
// itself (a marker-less config.yaml), the directive names it, defaulting to
// "data" for fragments that only carry entries for an existing root key.
func configDataRootKey(fragment string) (string, error) {
	for line := range strings.SplitSeq(fragment, "\n") {
		rest, ok := directiveValue(line, "kratos-kit:config-data-root ")
		if !ok {
			continue
		}
		if rest == "" || strings.ContainsAny(rest, ": \t") {
			return "", fmt.Errorf("config-data-root directive needs one root key name")
		}
		return rest, nil
	}
	return "data", nil
}

// configDataMarkerIndex finds the config-data marker inside one root key's
// block. The second return reports whether the root key exists at all, so the
// caller can tell "no section yet" from "hand-edited section without marker".
func configDataMarkerIndex(lines []string, rootKey string) (int, bool) {
	root := configRootIndex(lines, rootKey)
	if root < 0 {
		return -1, false
	}
	// A body-less root is written inline (`clients: {}  # marker`), so the
	// marker may sit on the root line itself.
	if strings.Contains(lines[root], "kratos-kit:config-data") {
		return root, true
	}
	for i := root + 1; i < len(lines); i++ {
		if isTopLevelLine(lines[i]) {
			break
		}
		if strings.Contains(lines[i], "kratos-kit:config-data") {
			return i, true
		}
	}
	return -1, true
}

// configRootIndex finds the line declaring one top-level YAML root key, in
// block form (`clients:`) or inline empty-mapping form (`clients: {}`), or -1.
func configRootIndex(lines []string, rootKey string) int {
	prefix := rootKey + ":"
	for i, line := range lines {
		if !isTopLevelLine(line) {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == prefix || strings.HasPrefix(trimmed, prefix+" ") {
			return i
		}
	}
	return -1
}

// expandConfigRoot rewrites an inline empty root (`clients: {}  # marker`) as a
// block root (`clients:` + indented marker) so entries can be inserted inside
// it, returning the new lines and the marker's new index.
func expandConfigRoot(lines []string, root int, rootKey, marker string) ([]string, int) {
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:root]...)
	out = append(out, rootKey+":", "  # "+marker)
	out = append(out, lines[root+1:]...)
	return out, root + 1
}

// isTopLevelLine reports whether a YAML line starts a top-level key (column
// zero, not a comment or a blank line).
func isTopLevelLine(line string) bool {
	if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
		return false
	}
	return line == strings.TrimLeft(line, " \t")
}
