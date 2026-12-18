package new

import "github.com/dxinli/kratos-kit/internal/apppath"

// layer is the layout package's application layer, aliased so flags, paths and
// tests keep using the same names.
type layer = apppath.Layer

// Untyped aliases keep flags, path joins and tests working with plain strings;
// the canonical values live in internal/apppath.
const (
	layerService   = apppath.Service
	layerAdmin     = apppath.Admin
	layerInterface = apppath.Interface
)
