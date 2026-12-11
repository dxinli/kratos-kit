package new

import (
	"path"
	"path/filepath"
	"sort"

	"github.com/dxinli/kratos-kit/internal/tool"
)

// compileArtifacts lists the compile artifacts for the summary. The conf and
// wire paths are deterministic. API artifacts are globbed from the app's API
// directory when the generator actually wrote them; otherwise the expected
// path is reported.
func compileArtifacts(projectRoot string, req tool.Request, name string) []string {
	artifacts := []string{path.Join(req.ConfPath, "conf.pb.go")}

	apiDir := filepath.Join(projectRoot, filepath.FromSlash(req.APIPath))
	matches, err := filepath.Glob(filepath.Join(apiDir, "*.pb.go"))
	if err == nil && len(matches) > 0 {
		sort.Strings(matches)
		for _, match := range matches {
			rel, err := filepath.Rel(projectRoot, match)
			if err != nil {
				continue
			}
			artifacts = append(artifacts, filepath.ToSlash(rel))
		}
	} else {
		artifacts = append(artifacts, path.Join(req.APIPath, name+".pb.go"))
	}

	artifacts = append(artifacts, path.Join(req.AppDir, "cmd", "wire_gen.go"))
	return artifacts
}
