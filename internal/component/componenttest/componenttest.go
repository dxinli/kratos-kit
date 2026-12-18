// Package componenttest holds fixtures shared by component tests outside the
// catalog and install packages. It stays test-only and never imports the
// install engine or the app commands.
package componenttest

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/dxinli/kratos-kit/internal/component"
)

// AppLifecycleCatalog builds a fixture catalog component whose seams target the
// service skeleton's app-params and app-servers markers, so install and drift
// checks exercise those seams without a special branch for any component.
func AppLifecycleCatalog(t *testing.T) *component.Service {
	t.Helper()
	catalog, err := component.LoadCatalog(fstest.MapFS{
		"mqtest/component.toml": {
			Data: []byte(`schema = 1
name = "mqtest"
category = "data"
layers = ["service"]
description = "fixture component for service app lifecycle seams"
seams = [
  { target = "cmd/main.go", marker = "app-params", template = "seams/app-params.txt.tmpl" },
  { target = "cmd/main.go", marker = "app-servers", template = "seams/app-servers.txt.tmpl" },
]
`),
		},
		"mqtest/seams/app-params.txt.tmpl":  {Data: []byte("mqConsumer *data.MQConsumer,")},
		"mqtest/seams/app-servers.txt.tmpl": {Data: []byte("mqConsumer,")},
	})
	if err != nil {
		t.Fatalf("load fixture catalog: %v", err)
	}
	return catalog
}

// RemoveLine drops the first line containing needle, failing when none match.
func RemoveLine(t *testing.T, content, needle string) string {
	t.Helper()
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	removed := false
	for _, line := range lines {
		if !removed && strings.Contains(line, needle) {
			removed = true
			continue
		}
		out = append(out, line)
	}
	if !removed {
		t.Fatalf("no line contains %q:\n%s", needle, content)
	}
	return strings.Join(out, "\n")
}
