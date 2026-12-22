package component

import (
	"fmt"
	"slices"
	"strings"
)

// Resolve error kinds reported by ResolveError.
const (
	ResolveUnknown = "unknown"
	ResolveLayer   = "layer"
	ResolveCycle   = "cycle"
)

// ResolveError describes why a component closure could not be resolved. It
// carries the stable kind so blueprint validation can map each failure to its
// own error code while install returns the human-readable message unchanged.
type ResolveError struct {
	Kind      string
	Component string
	Layer     string
	Allowed   []string
	Err       error
}

// Error renders the same messages the component installer reports.
func (e *ResolveError) Error() string {
	switch e.Kind {
	case ResolveUnknown:
		return fmt.Sprintf("component %q is not in the component catalog", e.Component)
	case ResolveLayer:
		return fmt.Sprintf("component %q does not allow the %s layer (allowed layers: %s)", e.Component, e.Layer, strings.Join(e.Allowed, ", "))
	case ResolveCycle:
		return fmt.Sprintf("component dependency cycle through %q", e.Component)
	default:
		if e.Err != nil {
			return e.Err.Error()
		}
		return "component resolution failed"
	}
}

// Unwrap exposes an underlying catalog error when one exists.
func (e *ResolveError) Unwrap() error { return e.Err }

// Resolve orders the requested component names and their requires closure
// dependencies-first, reporting an error for an unknown component, a layer the
// app does not allow, or a dependency cycle. It is the shared DAG resolver
// used by component installation and blueprint planning.
func Resolve(names []string, layer string, catalog Catalog) ([]Manifest, error) {
	if catalog == nil {
		return nil, &ResolveError{Kind: ResolveUnknown, Err: fmt.Errorf("component catalog is unavailable")}
	}
	ordered := make([]string, 0, len(names))
	byName := make(map[string]Manifest, len(names))
	visiting := map[string]bool{}
	done := map[string]bool{}
	var visit func(name string) error
	visit = func(name string) error {
		switch {
		case done[name]:
			return nil
		case visiting[name]:
			return &ResolveError{Kind: ResolveCycle, Component: name}
		}
		known, err := catalog.Known(name)
		if err != nil {
			return err
		}
		if !known {
			return &ResolveError{Kind: ResolveUnknown, Component: name}
		}
		manifest, err := catalog.Manifest(name)
		if err != nil {
			return err
		}
		if !slices.Contains(manifest.Layers, layer) {
			return &ResolveError{
				Kind:      ResolveLayer,
				Component: name,
				Layer:     layer,
				Allowed:   slices.Clone(manifest.Layers),
			}
		}
		visiting[name] = true
		for _, req := range manifest.Requires {
			if err := visit(req); err != nil {
				return err
			}
		}
		visiting[name] = false
		done[name] = true
		byName[name] = manifest
		ordered = append(ordered, name)
		return nil
	}
	for _, name := range names {
		if err := visit(name); err != nil {
			return nil, err
		}
	}
	manifests := make([]Manifest, 0, len(ordered))
	for _, name := range ordered {
		manifests = append(manifests, byName[name])
	}
	return manifests, nil
}
