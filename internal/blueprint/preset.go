package blueprint

import (
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/preset"
)

// ResolvePreset validates the applications and defaults declared by a preset
// when no blueprint file is used, sharing blueprint validation (ports,
// component layers/DAG closures, dependency direction/cycles, packs). The
// returned result has an empty Path. Preset resolution errors are returned as
// *preset.Error; application validation failures are returned as *Failure.
func ResolvePreset(ref, refPin, adrDir string, catalog component.Catalog) (*Result, error) {
	resolved, err := preset.Resolve(ref, refPin, catalog)
	if err != nil {
		return nil, err
	}
	doc := &document{policies: map[string]any{}}
	result, errs := validateDocument(doc, resolved, catalog, adrDir)
	if len(errs) > 0 {
		_ = resolved.Close()
		return nil, &Failure{Path: "", Errors: sortErrors(errs)}
	}
	result.Preset = resolved
	result.ADRDir = adrDir
	return result, nil
}
