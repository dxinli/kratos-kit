// Package preset implements preset loading, validation, inheritance merging
// and rule-pack derivation for the preset list/show commands and later
// orchestration/rendering tickets.
package preset

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/dxinli/kratos-kit/internal/gitsource"
)

// Source identifies where a resolved preset came from.
type Source struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Ref    string `json:"ref"`
	Commit string `json:"commit"`
}

// MarshalJSON emits kind/value for builtin and path sources, and adds ref and
// commit for git sources.
func (s Source) MarshalJSON() ([]byte, error) {
	if s.Kind == "git" {
		return json.Marshal(struct {
			Kind   string `json:"kind"`
			Value  string `json:"value"`
			Ref    string `json:"ref"`
			Commit string `json:"commit"`
		}{s.Kind, s.Value, s.Ref, s.Commit})
	}
	return json.Marshal(struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	}{s.Kind, s.Value})
}

// Equivalent reports whether two sources identify the same preset. Both
// sources need a non-empty kind; path values are compared after canonicalizing
// symlinks and cleaning, and value, ref and commit must match.
func (s Source) Equivalent(other Source) bool {
	if s.Kind == "" || s.Kind != other.Kind {
		return false
	}
	value, otherValue := s.Value, other.Value
	if s.Kind == "path" {
		value = gitsource.CanonicalPath(value)
		otherValue = gitsource.CanonicalPath(otherValue)
	}
	return value == otherValue && s.Ref == other.Ref && s.Commit == other.Commit
}

// Describe renders the source for human output.
func (s Source) Describe() string {
	switch s.Kind {
	case "builtin":
		return fmt.Sprintf("builtin (%s)", s.Value)
	case "path":
		return fmt.Sprintf("path (%s)", s.Value)
	case "git":
		ref := s.Ref
		if ref == "" {
			ref = "default HEAD"
		}
		return fmt.Sprintf("git %s (ref: %s, commit: %s)", s.Value, ref, s.Commit)
	default:
		return s.Value
	}
}

// Profile is one application layer's defaults in a resolved preset.
type Profile struct {
	Port       int      `json:"port"`
	Components []string `json:"components"`
}

// App is one preset application entry with defaults resolved against the
// final merged profiles.
type App struct {
	Name              string   `json:"name"`
	Layer             string   `json:"layer"`
	Port              int      `json:"port"`
	Components        []string `json:"components"`
	DependsOn         []string `json:"depends_on"`
	DependsOnDeclared bool     `json:"-"`
	Responsibility    string   `json:"responsibility"`
}

// Definition is a normalized, merged preset manifest.
type Definition struct {
	Name               string
	Description        string
	Extends            string
	Profiles           map[string]Profile
	Apps               []App
	ExtraPacks         []string
	Policies           map[string]any
	DocTemplate        string
	DocTemplateContent []byte
}

// Result is a resolved preset plus its root source, inheritance chain, derived
// potential rule packs and cleanup for temporary git clones.
type Result struct {
	Definition
	Source       Source
	ExtendsChain []string
	Packs        []string
	cleanups     []func() error
}

// Close removes temporary clones belonging to this result.
func (r *Result) Close() error {
	if r == nil {
		return nil
	}
	var firstErr error
	for _, cleanup := range slices.Backward(r.cleanups) {
		if err := cleanup(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	r.cleanups = nil
	return firstErr
}

func cloneProfile(p Profile) Profile {
	return Profile{Port: p.Port, Components: slices.Clone(p.Components)}
}

func cloneProfiles(in map[string]Profile) map[string]Profile {
	out := make(map[string]Profile, len(in))
	for layer, p := range in {
		out[layer] = cloneProfile(p)
	}
	return out
}

func clonePolicies(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	maps.Copy(out, in)
	return out
}

// ProfilesJSON is the stable JSON shape of the three profile layers.
type ProfilesJSON struct {
	Service   Profile `json:"service"`
	Admin     Profile `json:"admin"`
	Interface Profile `json:"interface"`
}

// ProfilesJSON converts the profile map into its fixed JSON shape.
func (d Definition) ProfilesJSON() ProfilesJSON {
	get := func(layer string) Profile {
		p, ok := d.Profiles[layer]
		if !ok {
			p = defaultProfile(layer)
		}
		if p.Components == nil {
			p.Components = []string{}
		}
		return p
	}
	return ProfilesJSON{
		Service:   get("service"),
		Admin:     get("admin"),
		Interface: get("interface"),
	}
}
