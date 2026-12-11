package api

import (
	"fmt"
	"github.com/dxinli/kratos-kit/internal/rewrite"
	"strings"
)

// apiRepoInterface is one Repo port plus the entity struct parsed from
// biz/repo.go.
type apiRepoInterface struct {
	Name   string // StoreRepo
	Entity string // Store
	// EntityFields are the entity struct's fields as parsed: Go names and
	// biz types, e.g. ID -> int64, CreatedAt -> *time.Time.
	EntityFields []apiRepoField
	Methods      []apiRepoMethod
}

// apiRepoMethod is one Repo method: its arguments (after ctx) and results.
type apiRepoMethod struct {
	Name    string
	Args    []apiRepoArg
	Results string // raw results, e.g. "(*Store, error)"
}

// apiRepoArg is one method argument.
type apiRepoArg struct {
	Name string // ID
	Type string // int64
}

// apiRepoField is one entity struct field as parsed from biz/repo.go.
type apiRepoField struct {
	Name string // ID
	Type string // int64, *string, *time.Time
}

// scanRepoInterfaces parses biz/repo.go: every Repo interface with its
// methods, the entity struct each interface returns, and the entity's
// fields. Adjustments REQUIREMENTS ﾧ7: hand-written declarations are kept,
// only parsed here.
func scanRepoInterfaces(content string) ([]apiRepoInterface, error) {
	if !strings.HasPrefix(strings.TrimSpace(content), "package ") {
		return nil, fmt.Errorf("biz/repo.go has no package declaration")
	}
	lines := strings.Split(content, "\n")

	// First pass: interfaces with methods, structs with fields.
	var (
		repos   []apiRepoInterface
		structs = map[string][]apiRepoField{}
		inBody  bool
		kind    string
		name    string
	)
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if !inBody {
			if header, ok := parseTypeHeader(line); ok {
				inBody, kind, name = true, header.kind, header.name
			}
			continue
		}
		switch {
		case line == "}":
			// The declaration closes on its own "}" line; kind-specific
			// cases must not consume it first (a struct body's "}" is not a
			// field, but it matches the struct case otherwise).
			inBody = false
		case kind == "interface" && looksLikeRepoMethod(line):
			method, ok := parseRepoMethodLine(line)
			if !ok {
				continue
			}
			if len(repos) == 0 || repos[len(repos)-1].Name != name {
				repos = append(repos, apiRepoInterface{Name: name})
			}
			repo := &repos[len(repos)-1]
			repo.Methods = append(repo.Methods, method)
			if repo.Entity == "" {
				if entity := entityFromResults(method.Results); entity != "" {
					repo.Entity = entity
				}
			}
		case kind == "struct":
			if field, ok := parseStructFieldLine(line); ok {
				structs[name] = append(structs[name], field)
			}
		default:
			// Braces inside bodies (oneof, inline comments) do not end the
			// declaration; the interface/struct close on the "}" line.
		}
	}

	// Second pass: the entity structs the Repos return. Hand-written
	// interfaces that return unknown entities simply have no proto fields.
	for i := range repos {
		repo := &repos[i]
		if repo.Entity == "" {
			continue
		}
		repo.EntityFields = structs[repo.Entity]
	}
	return repos, nil
}

// typeHeader splits one "type X interface {" / "type X struct {" line.
type typeHeader struct {
	kind string // interface or struct
	name string // StoreRepo / Store
}

// parseTypeHeader recognizes one type declaration line.
func parseTypeHeader(line string) (typeHeader, bool) {
	if !strings.HasPrefix(line, "type ") {
		return typeHeader{}, false
	}
	rest := strings.TrimSuffix(strings.TrimPrefix(line, "type "), "{")
	fields := strings.Fields(rest)
	if len(fields) == 2 && (fields[1] == "interface" || fields[1] == "struct") {
		return typeHeader{kind: fields[1], name: fields[0]}, true
	}
	return typeHeader{}, false
}

// looksLikeRepoMethod reports whether one interface-body line declares a
// method: it carries parentheses and a result clause ending in ")" or the
// bare "error" result.
func looksLikeRepoMethod(line string) bool {
	if !strings.Contains(line, "(") || !strings.Contains(line, ")") {
		return false
	}
	return strings.HasSuffix(line, ")") || strings.HasSuffix(line, "error")
}

// parseRepoMethodLine splits one Repo method line into name, args (ctx
// excluded) and the raw results clause.
func parseRepoMethodLine(line string) (apiRepoMethod, bool) {
	paren := strings.Index(line, "(")
	if paren < 0 {
		return apiRepoMethod{}, false
	}
	name := strings.TrimSpace(line[:paren])
	close := strings.Index(line[paren+1:], ")")
	if close < 0 {
		return apiRepoMethod{}, false
	}
	argsRaw := line[paren+1 : paren+1+close]
	results := strings.TrimSpace(line[paren+close+2:])
	if results != "" && results[len(results)-1] == '}' {
		results = results[:len(results)-1]
	}
	args := []apiRepoArg{}
	for _, arg := range rewrite.SplitTopLevelArgs(argsRaw) {
		parts := strings.Fields(arg)
		if len(parts) < 2 || parts[0] == "ctx" {
			continue
		}
		args = append(args, apiRepoArg{Name: parts[0], Type: parts[1]})
	}
	return apiRepoMethod{Name: name, Args: args, Results: results}, true
}

// parseStructFieldLine splits one struct field line: "ID int64" -> ID, int64.
func parseStructFieldLine(line string) (apiRepoField, bool) {
	if line == "" || strings.HasPrefix(line, "//") {
		return apiRepoField{}, false
	}
	eq := strings.Index(line, "=")
	if eq >= 0 {
		line = strings.TrimSpace(line[:eq])
	}
	parts := strings.Fields(line)
	if len(parts) < 2 {
		return apiRepoField{}, false
	}
	return apiRepoField{Name: parts[0], Type: strings.Join(parts[1:], " ")}, true
}

// entityFromResults derives the entity name from one method's results:
// "(*Store, error)" -> Store. The entity is the pointer result that is not
// the error; the outer result parens are stripped before the split, since
// rewrite.SplitTopLevelArgs counts them as nesting.
func entityFromResults(results string) string {
	results = strings.TrimSpace(results)
	if !strings.HasPrefix(results, "(") || !strings.HasSuffix(results, ")") {
		return ""
	}
	parts := rewrite.SplitTopLevelArgs(strings.TrimSuffix(strings.TrimPrefix(results, "("), ")"))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "*") && part != "*error" {
			entity := strings.TrimPrefix(part, "*")
			if entity != "" && !strings.ContainsAny(entity, " [.") {
				return entity
			}
		}
	}
	return ""
}
