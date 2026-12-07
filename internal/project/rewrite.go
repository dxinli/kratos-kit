package project

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/mod/modfile"
)

// projectIdentity is the set of values that identify a project: its Go module
// path, its short project name, and the prefix used for environment variables.
type projectIdentity struct {
	module    string
	name      string
	envPrefix string
}

var versionSuffixRE = regexp.MustCompile(`^v[0-9]+$`)

// readSourceIdentity derives the source identity from the layout root go.mod.
// It runs before any file is written so a missing or unreadable go.mod aborts
// the command without leaving a partial project behind.
func readSourceIdentity(layoutRoot string) (projectIdentity, error) {
	path := filepath.Join(layoutRoot, "go.mod")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return projectIdentity{}, fmt.Errorf("layout %s has no go.mod; cannot determine the source module", layoutRoot)
		}
		return projectIdentity{}, fmt.Errorf("read %s: %v", path, err)
	}
	file, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return projectIdentity{}, fmt.Errorf("parse %s: %v", path, err)
	}
	if file.Module == nil || file.Module.Mod.Path == "" {
		return projectIdentity{}, fmt.Errorf("%s has no module directive", path)
	}
	name := sourceProjectName(file.Module.Mod.Path)
	if name == "" {
		return projectIdentity{}, fmt.Errorf("%s has an empty module path", path)
	}
	return projectIdentity{
		module:    file.Module.Mod.Path,
		name:      name,
		envPrefix: envPrefixFromName(name),
	}, nil
}

// sourceProjectName returns the final path element of a module path, skipping a
// trailing major-version suffix such as /v2.
func sourceProjectName(modulePath string) string {
	parts := strings.Split(modulePath, "/")
	last := parts[len(parts)-1]
	if len(parts) > 1 && versionSuffixRE.MatchString(last) {
		last = parts[len(parts)-2]
	}
	return last
}

// envPrefixFromName uppercases a name and replaces every non-alphanumeric
// character with an underscore, e.g. "my-layout" -> "MY_LAYOUT". Trailing
// underscores are trimmed so a name such as "trailing-" still derives a prefix
// accepted by the validator, which rejects a trailing "_".
func envPrefixFromName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(name) {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return strings.TrimRight(b.String(), "_")
}

type textReplacement struct {
	old []byte
	new []byte
	// leftBoundary requires the match not to be preceded by an identifier
	// character, so a derived name inside a larger identifier such as
	// "kratos-layout/tools" is left alone.
	leftBoundary bool
}

// isIdentifierByte reports whether b may be part of an identifier adjacent to a
// derived project name.
func isIdentifierByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	case b == '_', b == '-':
		return true
	default:
		return false
	}
}

// identityRewriter performs a single left-to-right pass over file content. A
// matched source token is replaced once and skipped, so replacement output is
// never rescanned and target tokens containing source tokens cannot cascade.
type identityRewriter struct {
	replacements []textReplacement
	sourceName   string
	targetName   string
	rewriteBare  bool
}

func newIdentityRewriter(source, target projectIdentity) *identityRewriter {
	pairs := []struct {
		old, new     string
		leftBoundary bool
	}{
		{source.module, target.module, false},
		{regexp.QuoteMeta(source.module), regexp.QuoteMeta(target.module), false},
		{source.envPrefix + "_", target.envPrefix + "_", false},
		{"@" + source.name + "/", "@" + target.name + "/", true},
		{source.name + "-", target.name + "-", true},
		{source.name + "_", target.name + "_", true},
		{source.name + "/", target.name + "/", true},
	}
	seen := make(map[string]bool, len(pairs))
	var replacements []textReplacement
	for _, pair := range pairs {
		if pair.old == "" || pair.old == pair.new || seen[pair.old] {
			continue
		}
		seen[pair.old] = true
		replacements = append(replacements, textReplacement{
			old:          []byte(pair.old),
			new:          []byte(pair.new),
			leftBoundary: pair.leftBoundary,
		})
	}
	// Longest token first, so overlapping derived forms match their most
	// specific spelling (for example "@name/" before "name/").
	sort.SliceStable(replacements, func(i, j int) bool {
		return len(replacements[i].old) > len(replacements[j].old)
	})
	return &identityRewriter{
		replacements: replacements,
		sourceName:   source.name,
		targetName:   target.name,
		rewriteBare:  source.name != target.name,
	}
}

// rewrite returns the rewritten content and whether anything changed.
func (r *identityRewriter) rewrite(data []byte) ([]byte, bool) {
	if len(r.replacements) == 0 && !r.rewriteBare {
		return data, false
	}
	out := make([]byte, 0, len(data))
	i := 0
	lineStart := true
	for i < len(data) {
		if lineStart && r.rewriteBare {
			if consumed, replacement, ok := r.matchATXHeading(data, i); ok {
				out = append(out, replacement...)
				i += consumed
				lineStart = false
				continue
			}
		}
		if r.rewriteBare && data[i] == '`' {
			if consumed, replacement, ok := r.matchInlineCode(data, i); ok {
				out = append(out, replacement...)
				i += consumed
				lineStart = false
				continue
			}
		}
		matched := false
		for _, replacement := range r.replacements {
			if len(data)-i < len(replacement.old) || !bytes.HasPrefix(data[i:], replacement.old) {
				continue
			}
			if replacement.leftBoundary && i > 0 && isIdentifierByte(data[i-1]) {
				continue
			}
			out = append(out, replacement.new...)
			i += len(replacement.old)
			lineStart = false
			matched = true
			break
		}
		if matched {
			continue
		}
		b := data[i]
		out = append(out, b)
		i++
		lineStart = b == '\n'
	}
	return out, !bytes.Equal(out, data)
}

// atxHeadingRE splits an ATX heading line into its marker, heading text, and
// trailing whitespace/optional closing sequence.
var atxHeadingRE = regexp.MustCompile(`^( {0,3}#{1,6}[ \t]+)(.*?)((?:[ \t]+#+)?[ \t]*)$`)

// matchATXHeading reports whether the line beginning at start is a Markdown ATX
// heading whose text is exactly the source project name.
func (r *identityRewriter) matchATXHeading(data []byte, start int) (int, []byte, bool) {
	end := bytes.IndexByte(data[start:], '\n')
	if end < 0 {
		end = len(data)
	} else {
		end += start
	}
	line := data[start:end]
	var crlf []byte
	if len(line) > 0 && line[len(line)-1] == '\r' {
		crlf = line[len(line)-1:]
		line = line[:len(line)-1]
	}
	match := atxHeadingRE.FindSubmatch(line)
	if match == nil || string(match[2]) != r.sourceName {
		return 0, nil, false
	}
	replacement := make([]byte, 0, len(line)+len(r.targetName)-len(r.sourceName)+len(crlf))
	replacement = append(replacement, match[1]...)
	replacement = append(replacement, r.targetName...)
	replacement = append(replacement, match[3]...)
	replacement = append(replacement, crlf...)
	return end - start, replacement, true
}

// matchInlineCode reports whether the backtick span beginning at start has
// content exactly equal to the source project name.
func (r *identityRewriter) matchInlineCode(data []byte, start int) (int, []byte, bool) {
	openRun := 0
	for start+openRun < len(data) && data[start+openRun] == '`' {
		openRun++
	}
	contentStart := start + openRun
	for j := contentStart; j < len(data); {
		if data[j] != '`' {
			j++
			continue
		}
		closeRun := 0
		for j+closeRun < len(data) && data[j+closeRun] == '`' {
			closeRun++
		}
		if closeRun != openRun {
			j += closeRun
			continue
		}
		if string(data[contentStart:j]) != r.sourceName {
			return 0, nil, false
		}
		replacement := make([]byte, 0, j-contentStart+len(r.targetName)+2*openRun)
		replacement = append(replacement, data[start:contentStart]...)
		replacement = append(replacement, r.targetName...)
		replacement = append(replacement, data[j:j+closeRun]...)
		return j + closeRun - start, replacement, true
	}
	return 0, nil, false
}

// isBinaryContent reports whether data should be copied byte-for-byte: a NUL
// byte in the first 8 KiB or invalid UTF-8 anywhere marks it binary.
func isBinaryContent(data []byte) bool {
	prefix := data
	if len(prefix) > 8*1024 {
		prefix = prefix[:8*1024]
	}
	if bytes.IndexByte(prefix, 0) >= 0 {
		return true
	}
	return !utf8.Valid(data)
}
