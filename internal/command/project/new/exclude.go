package new

import (
	"strings"

	"github.com/dxinli/kratos-kit/internal/meta"
)

// isExcluded reports whether a layout-relative path is dropped from the
// generated skeleton: generated output, application and API examples, Compose
// service fragments, embedded app templates, protobuf/TypeScript/OpenAPI
// artefacts, local build directories, and the layout's own registry (project
// new always writes its own kratos-kit.toml). The app/ and api/ README
// placeholders survive so the generated project keeps their directory layout
// documentation.
func isExcluded(path string) bool {
	if path == "app/README.md" || path == "api/README.md" {
		return false
	}
	for _, prefix := range excludedPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	if strings.HasSuffix(path, ".pb.go") {
		return true
	}
	return path == "docs/openapi/openapi.yaml"
}

// excludedPrefixes are the layout-relative path prefixes isExcluded drops.
var excludedPrefixes = [...]string{
	".git/",
	"_output/",
	".tmp/",
	"app/",
	"api/",
	"deploy/compose/services/",
	"tools/kratos-kit/templates/",
	"clients/packages/types/src/gen/",
	meta.FileName,
}
