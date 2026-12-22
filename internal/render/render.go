// Package render executes the kit's text/template sources with one contract:
// missing template keys are errors, name helpers are available, and Go output
// can be formatted with the same error wording. App templates, component
// templates and generator templates all render through it.
package render

import (
	"fmt"
	"go/format"
	"strings"
	"text/template"
)

// templateFuncs holds the shared name helpers. It is read-only after package
// initialization, so every template execution shares one map.
var templateFuncs = template.FuncMap{
	"lowerFirst": lowerFirst,
	"upperFirst": upperFirst,
}

// Text executes one text/template with missingkey=error and the shared name
// helpers (lowerFirst / upperFirst). Text without a template action is
// returned as-is, skipping template construction and parsing.
func Text(name, text string, data any) (string, error) {
	if !strings.Contains(text, "{{") {
		return text, nil
	}
	tmpl, err := template.New(name).Funcs(templateFuncs).Option("missingkey=error").Parse(text)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %v", name, err)
	}
	var b strings.Builder
	b.Grow(len(text))
	if err := tmpl.Execute(&b, data); err != nil {
		return "", fmt.Errorf("render template %s: %v", name, err)
	}
	return b.String(), nil
}

// GoSource formats rendered Go source, mapping format failures to the file.
func GoSource(name, content string) (string, error) {
	formatted, err := format.Source([]byte(content))
	if err != nil {
		return "", fmt.Errorf("gofmt %s: %v", name, err)
	}
	return string(formatted), nil
}

// lowerFirst lower-cases the first byte of a name.
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// upperFirst upper-cases the first byte of a name.
func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
