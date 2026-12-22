package blueprint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/dxinli/kratos-kit/internal/naming"
)

var validLayers = []string{"service", "admin", "interface"}

type parser struct {
	errors []ValidationError
}

func (p *parser) add(path, code, format string, args ...any) {
	p.errors = append(p.errors, ValidationError{
		Path:    path,
		Code:    code,
		Message: fmt.Sprintf(format, args...),
	})
}

type document struct {
	schema   int
	schemaOK bool

	preset            string
	presetKeyPresent  bool
	presetSet         bool
	presetTypeInvalid bool

	presetRef        string
	presetRefPresent bool

	apps       []*parsedApp
	frontends  []*parsedFrontend
	externals  []*parsedExternal
	ownership  []*parsedOwnership
	policies   map[string]any
	policiesOK bool
}

type parsedApp struct {
	name    string
	nameOK  bool
	layer   string
	layerOK bool

	portPresent bool
	port        int
	portOK      bool

	componentsPresent bool
	components        []string
	componentsValid   []bool
	componentsFieldOK bool

	dependsOnDeclared bool
	dependsOn         []string
	dependsOnValid    []bool
	dependsOnFieldOK  bool

	externalDeps        []string
	externalDepsValid   []bool
	externalDepsFieldOK bool

	responsibility         string
	responsibilityDeclared bool

	dataOwnership        []string
	dataOwnershipValid   []bool
	dataOwnershipFieldOK bool

	adrs        []string
	adrsValid   []bool
	adrsFieldOK bool
}

type parsedFrontend struct {
	name   string
	nameOK bool

	framework   string
	frameworkOK bool
	kind        string
	kindOK      bool

	dependsOnDeclared bool
	dependsOn         []string
	dependsOnValid    []bool
	dependsOnFieldOK  bool

	responsibility         string
	responsibilityDeclared bool

	adrs        []string
	adrsValid   []bool
	adrsFieldOK bool
}

type parsedExternal struct {
	name        string
	nameOK      bool
	kind        string
	kindOK      bool
	description string
}

type parsedOwnership struct {
	subject     string
	subjectOK   bool
	owner       string
	ownerOK     bool
	description string
}

func parseDocument(data []byte) (*document, []ValidationError) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, []ValidationError{{
			Path:    "",
			Code:    "schema_invalid",
			Message: fmt.Sprintf("parse blueprint: %v", err),
		}}
	}
	if raw == nil {
		raw = map[string]any{}
	}
	p := &parser{}
	doc := &document{policies: map[string]any{}}
	allowed := []string{"schema", "preset", "preset_ref", "app", "frontend", "external_system", "data_ownership", "policies"}
	checkUnknown(p, raw, "", allowed...)

	if v, ok := raw["schema"]; !ok {
		p.add("schema", "schema_invalid", "schema is required and must be 1")
	} else if n, ok := v.(int64); !ok {
		p.add("schema", "schema_invalid", "schema must be integer 1")
	} else if n != 1 {
		p.add("schema", "schema_invalid", "unsupported blueprint schema %d, want 1", n)
	} else {
		doc.schema = int(n)
		doc.schemaOK = true
	}

	if v, ok := raw["preset"]; ok {
		doc.presetKeyPresent = true
		if s, ok := v.(string); !ok {
			doc.presetTypeInvalid = true
			p.add("preset", "schema_invalid", "preset must be a string")
		} else {
			doc.preset = s
			doc.presetSet = true
		}
	}
	if v, ok := raw["preset_ref"]; ok {
		if s, ok := v.(string); !ok {
			p.add("preset_ref", "schema_invalid", "preset_ref must be a string")
		} else {
			doc.presetRef = s
			doc.presetRefPresent = true
		}
	}

	if v, ok := raw["app"]; ok {
		if list, ok := asTableList(v); ok {
			for i, m := range list {
				doc.apps = append(doc.apps, parseApp(p, i, m))
			}
		} else {
			p.add("app", "schema_invalid", "app must be an array of tables")
		}
	}
	if v, ok := raw["frontend"]; ok {
		if list, ok := asTableList(v); ok {
			for i, m := range list {
				doc.frontends = append(doc.frontends, parseFrontend(p, i, m))
			}
		} else {
			p.add("frontend", "schema_invalid", "frontend must be an array of tables")
		}
	}
	if v, ok := raw["external_system"]; ok {
		if list, ok := asTableList(v); ok {
			for i, m := range list {
				doc.externals = append(doc.externals, parseExternal(p, i, m))
			}
		} else {
			p.add("external_system", "schema_invalid", "external_system must be an array of tables")
		}
	}
	if v, ok := raw["data_ownership"]; ok {
		if list, ok := asTableList(v); ok {
			for i, m := range list {
				doc.ownership = append(doc.ownership, parseOwnership(p, i, m))
			}
		} else {
			p.add("data_ownership", "schema_invalid", "data_ownership must be an array of tables")
		}
	}
	if v, ok := raw["policies"]; ok {
		if m, ok := v.(map[string]any); !ok {
			p.add("policies", "schema_invalid", "policies must be a table")
		} else {
			doc.policiesOK = true
			keys := make([]string, 0, len(m))
			for key := range m {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			for _, key := range keys {
				value, ok := normalizePolicyValue(m[key])
				if !ok {
					p.add("policies."+key, "invalid_policy_override", "policy value must be a string, integer or boolean")
					continue
				}
				doc.policies[key] = value
			}
		}
	}
	return doc, p.errors
}

func asTableList(v any) ([]map[string]any, bool) {
	switch typed := v.(type) {
	case []map[string]any:
		return typed, true
	case []any:
		out := make([]map[string]any, len(typed))
		for i, item := range typed {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, false
			}
			out[i] = m
		}
		return out, true
	default:
		return nil, false
	}
}

func checkUnknown(p *parser, m map[string]any, base string, allowed ...string) {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if slices.Contains(allowed, key) {
			continue
		}
		path := key
		if base != "" {
			path = base + "." + key
		}
		p.add(path, "unknown_field", "unknown field")
	}
}

func parseApp(p *parser, idx int, m map[string]any) *parsedApp {
	base := fmt.Sprintf("app[%d]", idx)
	checkUnknown(p, m, base,
		"name", "layer", "port", "components", "depends_on", "external_deps",
		"responsibility", "data_ownership", "adrs")
	a := &parsedApp{
		externalDepsFieldOK:  true,
		dataOwnershipFieldOK: true,
		adrsFieldOK:          true,
		componentsFieldOK:    true,
	}
	if v, ok := m["name"]; !ok {
		p.add(base+".name", "schema_invalid", "app name is required")
	} else if s, ok := v.(string); !ok {
		p.add(base+".name", "schema_invalid", "app name must be a string")
	} else if s == "" {
		p.add(base+".name", "schema_invalid", "app name is required")
	} else if !naming.ValidName(s) {
		p.add(base+".name", "schema_invalid", "app name %q must match %s", s, naming.NamePattern)
	} else {
		a.name = s
		a.nameOK = true
	}
	if v, ok := m["layer"]; !ok {
		p.add(base+".layer", "invalid_layer", "app layer is required")
	} else if s, ok := v.(string); !ok {
		p.add(base+".layer", "invalid_layer", "app layer must be a string")
	} else if s == "" {
		p.add(base+".layer", "invalid_layer", "app layer is required")
	} else if !slices.Contains(validLayers, s) {
		p.add(base+".layer", "invalid_layer", "invalid layer %q, want one of service, admin, interface", s)
	} else {
		a.layer = s
		a.layerOK = true
	}
	if v, ok := m["port"]; ok {
		a.portPresent = true
		switch n := v.(type) {
		case int64:
			if n < 1 || n > 65535 {
				p.add(base+".port", "schema_invalid", "port %d must be within 1..65535", n)
			} else {
				a.port = int(n)
				a.portOK = true
			}
		default:
			p.add(base+".port", "schema_invalid", "port must be an integer")
		}
	}
	if v, ok := m["components"]; ok {
		a.componentsPresent = true
		a.components, a.componentsValid, a.componentsFieldOK = parseStringList(p, v, base+".components")
	}
	if v, ok := m["depends_on"]; ok {
		a.dependsOnDeclared = true
		a.dependsOn, a.dependsOnValid, a.dependsOnFieldOK = parseStringList(p, v, base+".depends_on")
	}
	if v, ok := m["external_deps"]; ok {
		a.externalDeps, a.externalDepsValid, a.externalDepsFieldOK = parseStringList(p, v, base+".external_deps")
	}
	if v, ok := m["responsibility"]; ok {
		if s, ok := v.(string); !ok {
			p.add(base+".responsibility", "schema_invalid", "responsibility must be a string")
		} else {
			a.responsibility = s
			a.responsibilityDeclared = true
		}
	}
	if v, ok := m["data_ownership"]; ok {
		a.dataOwnership, a.dataOwnershipValid, a.dataOwnershipFieldOK = parseStringList(p, v, base+".data_ownership")
	}
	if v, ok := m["adrs"]; ok {
		a.adrs, a.adrsValid, a.adrsFieldOK = parseStringList(p, v, base+".adrs")
	}
	return a
}

func parseFrontend(p *parser, idx int, m map[string]any) *parsedFrontend {
	base := fmt.Sprintf("frontend[%d]", idx)
	checkUnknown(p, m, base, "name", "framework", "kind", "depends_on", "responsibility", "adrs")
	f := &parsedFrontend{dependsOnFieldOK: true, adrsFieldOK: true}
	if v, ok := m["name"]; !ok {
		p.add(base+".name", "schema_invalid", "frontend name is required")
	} else if s, ok := v.(string); !ok {
		p.add(base+".name", "schema_invalid", "frontend name must be a string")
	} else if s == "" {
		p.add(base+".name", "schema_invalid", "frontend name is required")
	} else if !naming.ValidName(s) {
		p.add(base+".name", "schema_invalid", "frontend name %q must match %s", s, naming.NamePattern)
	} else {
		f.name = s
		f.nameOK = true
	}
	if v, ok := m["framework"]; !ok {
		p.add(base+".framework", "schema_invalid", "frontend framework is required")
	} else if s, ok := v.(string); !ok {
		p.add(base+".framework", "schema_invalid", "frontend framework must be a string")
	} else if s == "" {
		p.add(base+".framework", "schema_invalid", "frontend framework is required")
	} else if !naming.ValidName(s) {
		p.add(base+".framework", "schema_invalid", "frontend framework %q must match %s", s, naming.NamePattern)
	} else {
		f.framework = s
		f.frameworkOK = true
	}
	if v, ok := m["kind"]; !ok {
		p.add(base+".kind", "schema_invalid", "frontend kind is required")
	} else if s, ok := v.(string); !ok {
		p.add(base+".kind", "schema_invalid", "frontend kind must be a string")
	} else if !slices.Contains([]string{"web", "mobile", "desktop"}, s) {
		p.add(base+".kind", "schema_invalid", "invalid frontend kind %q, want one of web, mobile, desktop", s)
	} else {
		f.kind = s
		f.kindOK = true
	}
	if v, ok := m["depends_on"]; ok {
		f.dependsOnDeclared = true
		f.dependsOn, f.dependsOnValid, f.dependsOnFieldOK = parseStringList(p, v, base+".depends_on")
	}
	if v, ok := m["responsibility"]; ok {
		if s, ok := v.(string); !ok {
			p.add(base+".responsibility", "schema_invalid", "responsibility must be a string")
		} else {
			f.responsibility = s
			f.responsibilityDeclared = true
		}
	}
	if v, ok := m["adrs"]; ok {
		f.adrs, f.adrsValid, f.adrsFieldOK = parseStringList(p, v, base+".adrs")
	}
	return f
}

func parseExternal(p *parser, idx int, m map[string]any) *parsedExternal {
	base := fmt.Sprintf("external_system[%d]", idx)
	checkUnknown(p, m, base, "name", "kind", "description")
	e := &parsedExternal{}
	if v, ok := m["name"]; !ok {
		p.add(base+".name", "schema_invalid", "external system name is required")
	} else if s, ok := v.(string); !ok {
		p.add(base+".name", "schema_invalid", "external system name must be a string")
	} else if s == "" {
		p.add(base+".name", "schema_invalid", "external system name is required")
	} else if !naming.ValidName(s) {
		p.add(base+".name", "schema_invalid", "external system name %q must match %s", s, naming.NamePattern)
	} else {
		e.name = s
		e.nameOK = true
	}
	if v, ok := m["kind"]; !ok {
		p.add(base+".kind", "schema_invalid", "external system kind is required")
	} else if s, ok := v.(string); !ok {
		p.add(base+".kind", "schema_invalid", "external system kind must be a string")
	} else if !slices.Contains([]string{"grpc", "http", "mq", "database", "other"}, s) {
		p.add(base+".kind", "schema_invalid", "invalid external system kind %q, want one of grpc, http, mq, database, other", s)
	} else {
		e.kind = s
		e.kindOK = true
	}
	if v, ok := m["description"]; ok {
		if s, ok := v.(string); !ok {
			p.add(base+".description", "schema_invalid", "description must be a string")
		} else {
			e.description = s
		}
	}
	return e
}

func parseOwnership(p *parser, idx int, m map[string]any) *parsedOwnership {
	base := fmt.Sprintf("data_ownership[%d]", idx)
	checkUnknown(p, m, base, "subject", "owner", "description")
	o := &parsedOwnership{}
	if v, ok := m["subject"]; !ok {
		p.add(base+".subject", "schema_invalid", "data ownership subject is required")
	} else if s, ok := v.(string); !ok {
		p.add(base+".subject", "schema_invalid", "data ownership subject must be a string")
	} else if s == "" {
		p.add(base+".subject", "schema_invalid", "data ownership subject is required")
	} else {
		o.subject = s
		o.subjectOK = true
	}
	if v, ok := m["owner"]; !ok {
		p.add(base+".owner", "schema_invalid", "data ownership owner is required")
	} else if s, ok := v.(string); !ok {
		p.add(base+".owner", "schema_invalid", "data ownership owner must be a string")
	} else if s == "" {
		p.add(base+".owner", "schema_invalid", "data ownership owner is required")
	} else {
		o.owner = s
		o.ownerOK = true
	}
	if v, ok := m["description"]; ok {
		if s, ok := v.(string); !ok {
			p.add(base+".description", "schema_invalid", "description must be a string")
		} else {
			o.description = s
		}
	}
	return o
}

// parseStringList decodes one TOML array of strings, reporting non-string
// elements individually and preserving indices through the valid mask.
func parseStringList(p *parser, v any, path string) (values []string, valid []bool, ok bool) {
	items, ok := v.([]any)
	if !ok {
		if strings.HasPrefix(fmt.Sprintf("%T", v), "[]") {
			// BurntSushi may return a typed empty slice for an empty array.
			return []string{}, []bool{}, true
		}
		p.add(path, "schema_invalid", "must be an array of strings")
		return nil, nil, false
	}
	values = make([]string, len(items))
	valid = make([]bool, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			p.add(fmt.Sprintf("%s[%d]", path, i), "schema_invalid", "must be a string")
			continue
		}
		values[i] = s
		valid[i] = true
	}
	return values, valid, true
}

func normalizePolicyValue(value any) (any, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	case bool:
		return typed, true
	case int64:
		return typed, true
	case int:
		return int64(typed), true
	default:
		return nil, false
	}
}

func policyKind(value any) string {
	switch value.(type) {
	case string:
		return "string"
	case bool:
		return "bool"
	case int64, int:
		return "int"
	default:
		return fmt.Sprintf("%T", value)
	}
}
