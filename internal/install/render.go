package install

import (
	"fmt"
	"go/format"
	"strings"
	"text/template"
)

// renderTemplate executes one component template or fragment with the run data.
func renderTemplate(name, text string, data installData) (string, error) {
	tmpl, err := template.New(name).Option("missingkey=error").Parse(text)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %v", name, err)
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, data); err != nil {
		return "", fmt.Errorf("render template %s: %v", name, err)
	}
	return b.String(), nil
}

// gofmtSource formats Go source, mapping format failures to the file.
func gofmtSource(source []byte) ([]byte, error) {
	formatted, err := format.Source(source)
	if err != nil {
		return nil, err
	}
	return formatted, nil
}
