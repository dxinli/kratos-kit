package new

import "github.com/dxinli/kratos-kit/internal/layout"

// layer is the layout package's application layer, aliased so flags, paths and
// tests keep using the same names.
type layer = layout.Layer

// Untyped aliases keep flags, path joins and tests working with plain strings;
// the canonical values live in internal/layout.
const (
	layerService   = layout.Service
	layerInterface = layout.Interface
)
