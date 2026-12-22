// Package adr parses and validates the minimal ADR frontmatter contract
// shared by documentation rendering and `docs check --adr`. Only the leading
// frontmatter block is inspected; the Markdown body is never validated.
package adr

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Supported ADR frontmatter statuses.
const (
	StatusProposed   = "proposed"
	StatusAccepted   = "accepted"
	StatusSuperseded = "superseded"
	StatusDeprecated = "deprecated"
)

var (
	formalNameRE = regexp.MustCompile(`^([0-9]{4})-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
	idRE         = regexp.MustCompile(`^[0-9]{4}$`)
	scopeItemRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	keyRE        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
)

var knownFields = []string{"id", "title", "status", "scope", "supersedes"}

// Record is one parsed formal ADR with valid frontmatter.
type Record struct {
	File       string
	ID         string
	Title      string
	Status     string
	Scope      []string
	Supersedes []string
}

// Error is one field-level ADR validation failure. File is the ADR file name
// (basename) so callers can prefix the display directory they use.
type Error struct {
	File    string
	Field   string
	Message string
}

func (e *Error) Error() string {
	if e.File == "" {
		return e.Field + ": " + e.Message
	}
	if e.Field == "" {
		return e.File + ": " + e.Message
	}
	return e.File + ": " + e.Field + ": " + e.Message
}

// Result is the deterministic result of scanning an ADR directory.
type Result struct {
	ADRs    []Record
	Checked int
	Skipped int
	Errors  []Error
}

// IsFormalFilename reports whether name follows the formal ADR naming rule
// `<4 digits>-<slug>.md`.
func IsFormalFilename(name string) bool {
	return formalNameRE.MatchString(filepath.Base(name))
}

func filenameID(name string) (string, bool) {
	match := formalNameRE.FindStringSubmatch(filepath.Base(name))
	if match == nil {
		return "", false
	}
	return match[1], true
}

// ParseFile reads one ADR file and parses its frontmatter. The returned error
// is an I/O failure only; frontmatter problems are returned as field errors.
func ParseFile(path string) (Record, bool, []Error, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Record{File: filepath.Base(path)}, false, nil, err
	}
	rec, has, errs := ParseContent(filepath.Base(path), data)
	return rec, has, errs, nil
}

// ParseContent parses the frontmatter of one file. hasFrontmatter is false
// when the first line is not `---`; such files are free-form and skipped.
// The returned validation errors exclude cross-file checks (duplicate IDs and
// supersedes existence), which LoadDir adds.
func ParseContent(file string, data []byte) (Record, bool, []Error) {
	base := filepath.Base(file)
	rec := Record{File: base}
	if !bytes.HasPrefix(data, []byte("---")) {
		return rec, false, nil
	}
	normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	lines := strings.Split(normalized, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return rec, false, nil
	}
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx == -1 {
		return rec, true, []Error{{File: base, Field: "frontmatter", Message: "frontmatter is not closed with ---"}}
	}
	fields, parseErrs := parseYAMLSubset(lines[1:closeIdx], base)
	if len(parseErrs) > 0 {
		sortErrors(parseErrs)
		return rec, true, parseErrs
	}
	errs := validateFields(base, fields, &rec)
	sortErrors(errs)
	return rec, true, errs
}

func sortErrors(errs []Error) {
	slices.SortStableFunc(errs, func(a, b Error) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		if c := strings.Compare(a.Field, b.Field); c != 0 {
			return c
		}
		return strings.Compare(a.Message, b.Message)
	})
}

// LoadDir scans dir for formal ADR files and validates their frontmatter and
// cross-file references. A missing directory is an empty successful scan.
func LoadDir(dir string) (Result, error) {
	res := Result{ADRs: []Record{}, Errors: []Error{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return res, nil
		}
		return Result{}, err
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int {
		return strings.Compare(a.Name(), b.Name())
	})
	presentIDs := map[string]bool{}
	var valid []Record
	var idRecords []Record
	var errs []Error
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, name)
		if info, statErr := os.Stat(path); statErr == nil && info.IsDir() {
			continue
		}
		if !IsFormalFilename(name) {
			res.Skipped++
			continue
		}
		if id, ok := filenameID(name); ok {
			presentIDs[id] = true
		}
		rec, has, fileErrs, readErr := ParseFile(path)
		if readErr != nil {
			return Result{}, readErr
		}
		if !has {
			res.Skipped++
			continue
		}
		res.Checked++
		if rec.ID != "" {
			idRecords = append(idRecords, rec)
		}
		if len(fileErrs) > 0 {
			errs = append(errs, fileErrs...)
			continue
		}
		valid = append(valid, rec)
	}
	// Duplicate IDs are a cross-file property: collect the declared ID from
	// every eligible file even when other fields in that file are invalid.
	seenIDs := map[string]string{}
	for _, rec := range idRecords {
		if prev, dup := seenIDs[rec.ID]; dup {
			errs = append(errs, Error{
				File:    rec.File,
				Field:   "id",
				Message: fmt.Sprintf("duplicate ADR id %q (also used by %s)", rec.ID, prev),
			})
			continue
		}
		seenIDs[rec.ID] = rec.File
	}
	for _, rec := range valid {
		for _, sup := range rec.Supersedes {
			if !presentIDs[sup] {
				errs = append(errs, Error{
					File:    rec.File,
					Field:   "supersedes",
					Message: fmt.Sprintf("superseded ADR %q was not found", sup),
				})
			}
		}
	}
	sortErrors(errs)
	res.Errors = errs
	res.ADRs = valid
	return res, nil
}

func validateFields(file string, fields map[string]fieldValue, rec *Record) []Error {
	var errs []Error
	add := func(field, format string, args ...any) {
		errs = append(errs, Error{File: file, Field: field, Message: fmt.Sprintf(format, args...)})
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if !slices.Contains(knownFields, key) {
			add(key, "unknown field %q", key)
		}
	}
	for _, required := range []string{"id", "title", "status", "scope"} {
		if _, ok := fields[required]; !ok {
			add(required, "missing required field %q", required)
		}
	}
	idValid := false
	if value, ok := fields["id"]; ok {
		switch {
		case value.kind != kindScalar:
			add("id", "id must be a string")
		case !idRE.MatchString(value.scalar):
			add("id", "id %q must be a 4-digit string", value.scalar)
		default:
			idValid = true
			rec.ID = value.scalar
			if prefix, formal := filenameID(file); formal && prefix != value.scalar {
				add("id", "id %q does not match filename prefix %q", value.scalar, prefix)
			}
		}
	}
	if value, ok := fields["title"]; ok {
		switch {
		case value.kind != kindScalar:
			add("title", "title must be a string")
		case strings.TrimSpace(value.scalar) == "":
			add("title", "title must not be empty")
		default:
			rec.Title = value.scalar
		}
	}
	if value, ok := fields["status"]; ok {
		if value.kind != kindScalar {
			add("status", "status must be a string")
		} else {
			switch value.scalar {
			case StatusProposed, StatusAccepted, StatusSuperseded, StatusDeprecated:
				rec.Status = value.scalar
			default:
				add("status", "unknown status %q (want %s, %s, %s or %s)", value.scalar, StatusProposed, StatusAccepted, StatusSuperseded, StatusDeprecated)
			}
		}
	}
	if value, ok := fields["scope"]; ok {
		if value.kind != kindList {
			add("scope", "scope must be a non-empty string array")
		} else if len(value.list) == 0 {
			add("scope", "scope must be a non-empty string array")
		} else {
			for _, item := range value.list {
				if !scopeItemRE.MatchString(item) {
					add("scope", "scope item %q must be a non-empty identifier", item)
				}
			}
			rec.Scope = slices.Clone(value.list)
		}
	}
	if value, ok := fields["supersedes"]; ok {
		if value.kind != kindList {
			add("supersedes", "supersedes must be a string array")
		} else {
			for _, item := range value.list {
				if !idRE.MatchString(item) {
					add("supersedes", "supersede ID %q must be a 4-digit string", item)
				}
			}
			rec.Supersedes = slices.Clone(value.list)
			if idValid && slices.Contains(value.list, rec.ID) {
				add("supersedes", "ADR %s cannot supersede itself", rec.ID)
			}
		}
	}
	return errs
}

type valueKind int

const (
	kindScalar valueKind = iota
	kindList
)

type fieldValue struct {
	kind   valueKind
	scalar string
	list   []string
}

func parseYAMLSubset(lines []string, file string) (map[string]fieldValue, []Error) {
	fields := map[string]fieldValue{}
	var errs []Error
	add := func(field, format string, args ...any) {
		errs = append(errs, Error{File: file, Field: field, Message: fmt.Sprintf(format, args...)})
	}
	for i := 0; i < len(lines); {
		raw := lines[i]
		i++
		if isBlankOrComment(raw) {
			continue
		}
		if hasIndent(raw) {
			add("frontmatter", "unexpected indentation: %q", strings.TrimSpace(raw))
			continue
		}
		key, rest, ok := strings.Cut(raw, ":")
		key = strings.TrimSpace(key)
		if !ok || !keyRE.MatchString(key) {
			add("frontmatter", "malformed YAML line %q", strings.TrimSpace(raw))
			continue
		}
		if _, dup := fields[key]; dup {
			add(key, "duplicate field %q", key)
			continue
		}
		rest = strings.TrimSpace(rest)
		clean := strings.TrimSpace(stripComment(rest))
		if clean == "" {
			var items []string
			hasList := false
			for i < len(lines) {
				line := lines[i]
				if isBlankOrComment(line) {
					i++
					continue
				}
				trim := strings.TrimSpace(line)
				if trim == "-" {
					items = append(items, "")
					hasList = true
					i++
					continue
				}
				if !strings.HasPrefix(trim, "- ") && !strings.HasPrefix(trim, "-\t") {
					break
				}
				itemRaw := strings.TrimSpace(trim[1:])
				item, err := parseScalar(itemRaw)
				if err != nil {
					add("frontmatter", "invalid YAML list item for %q: %v", key, err)
				} else {
					items = append(items, item)
				}
				hasList = true
				i++
			}
			if hasList {
				fields[key] = fieldValue{kind: kindList, list: items}
			} else {
				fields[key] = fieldValue{kind: kindScalar, scalar: ""}
			}
			continue
		}
		if strings.HasPrefix(clean, "[") {
			items, err := parseFlowList(clean)
			if err != nil {
				add("frontmatter", "invalid YAML list for %q: %v", key, err)
				continue
			}
			fields[key] = fieldValue{kind: kindList, list: items}
			continue
		}
		scalar, err := parseScalar(rest)
		if err != nil {
			add("frontmatter", "invalid YAML scalar for %q: %v", key, err)
			continue
		}
		fields[key] = fieldValue{kind: kindScalar, scalar: scalar}
	}
	return fields, errs
}

func isBlankOrComment(line string) bool {
	trim := strings.TrimSpace(line)
	return trim == "" || strings.HasPrefix(trim, "#")
}

func hasIndent(line string) bool {
	return len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
}

// stripComment removes a YAML comment from s outside quotes. A `#` starts a
// comment at the start of the value or when preceded by whitespace.
func stripComment(s string) string {
	inSingle, inDouble, escaped := false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inDouble {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case '#':
			if i == 0 || s[i-1] == ' ' || s[i-1] == '\t' {
				return strings.TrimRight(s[:i], " \t")
			}
		}
	}
	return s
}

func parseScalar(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	switch raw[0] {
	case '|', '>':
		return "", fmt.Errorf("multiline scalars are not supported")
	case '&':
		return "", fmt.Errorf("anchors are not supported")
	case '*':
		return "", fmt.Errorf("aliases are not supported")
	case '!':
		return "", fmt.Errorf("tags are not supported")
	case '"':
		end := -1
		for i := 1; i < len(raw); i++ {
			if raw[i] == '\\' {
				i++
				continue
			}
			if raw[i] == '"' {
				end = i
				break
			}
		}
		if end == -1 {
			return "", fmt.Errorf("unterminated double-quoted string")
		}
		value, err := strconv.Unquote(raw[:end+1])
		if err != nil {
			return "", fmt.Errorf("invalid double-quoted string: %v", err)
		}
		if err := ensureTrailingComment(raw[end+1:]); err != nil {
			return "", err
		}
		return value, nil
	case '\'':
		var b strings.Builder
		i := 1
		closed := false
		for i < len(raw) {
			c := raw[i]
			if c == '\'' {
				if i+1 < len(raw) && raw[i+1] == '\'' {
					b.WriteByte('\'')
					i += 2
					continue
				}
				closed = true
				i++
				break
			}
			b.WriteByte(c)
			i++
		}
		if !closed {
			return "", fmt.Errorf("unterminated single-quoted string")
		}
		if err := ensureTrailingComment(raw[i:]); err != nil {
			return "", err
		}
		return b.String(), nil
	case '[', '{':
		return "", fmt.Errorf("unexpected flow collection")
	}
	value := strings.TrimSpace(stripComment(raw))
	return value, nil
}

func ensureTrailingComment(rest string) error {
	rest = strings.TrimSpace(rest)
	if rest == "" || strings.HasPrefix(rest, "#") {
		return nil
	}
	return fmt.Errorf("unexpected characters after quoted scalar")
}

func parseFlowList(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "[") {
		return nil, fmt.Errorf("expected [")
	}
	end := -1
	inSingle, inDouble, escaped := false, false, false
	for i := 1; i < len(raw); i++ {
		c := raw[i]
		if inDouble {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				if i+1 < len(raw) && raw[i+1] == '\'' {
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case ']':
			end = i
			i = len(raw)
		}
	}
	if end == -1 {
		return nil, fmt.Errorf("missing closing ]")
	}
	if err := ensureTrailingComment(raw[end+1:]); err != nil {
		return nil, err
	}
	inner := raw[1:end]
	if strings.TrimSpace(inner) == "" {
		return []string{}, nil
	}
	var parts []string
	start := 0
	inSingle, inDouble, escaped = false, false, false
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if inDouble {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inDouble = false
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				if i+1 < len(inner) && inner[i+1] == '\'' {
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		switch c {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case ',':
			parts = append(parts, inner[start:i])
			start = i + 1
		}
	}
	parts = append(parts, inner[start:])
	if len(parts) > 1 && strings.TrimSpace(parts[len(parts)-1]) == "" {
		parts = parts[:len(parts)-1]
	}
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty list item")
		}
		if strings.HasPrefix(part, "[") || strings.HasPrefix(part, "{") {
			return nil, fmt.Errorf("nested collections are not supported")
		}
		value, err := parseScalar(part)
		if err != nil {
			return nil, err
		}
		items = append(items, value)
	}
	return items, nil
}
