package blueprint

import (
	"maps"
	"slices"

	"github.com/dxinli/kratos-kit/internal/docs"
)

// DocsRelations converts a resolved blueprint into the decoupled relations
// model consumed by documentation rendering.
func (r *Result) DocsRelations() docs.Relations {
	if r == nil {
		return docs.Relations{}
	}
	rel := docs.Relations{
		Present:         true,
		Policies:        map[string]any{},
		Apps:            make([]docs.RelationApp, 0, len(r.Apps)),
		Frontends:       make([]docs.RelationFrontend, 0, len(r.Frontends)),
		ExternalSystems: make([]docs.RelationExternalSystem, 0, len(r.ExternalSystems)),
		DataOwnership:   make([]docs.RelationDataOwnership, 0, len(r.DataOwnership)),
	}
	for _, app := range r.Apps {
		rel.Apps = append(rel.Apps, docs.RelationApp{
			Name:                   app.Name,
			DependsOn:              slices.Clone(app.DependsOn),
			DependsOnDeclared:      app.DependsOnDeclared,
			ExternalDeps:           slices.Clone(app.ExternalDeps),
			Responsibility:         app.Responsibility,
			ResponsibilityDeclared: app.ResponsibilityDeclared,
			DataOwnership:          slices.Clone(app.DataOwnership),
			ADRs:                   slices.Clone(app.ADRs),
		})
	}
	for _, frontend := range r.Frontends {
		rel.Frontends = append(rel.Frontends, docs.RelationFrontend{
			Name:                   frontend.Name,
			Framework:              frontend.Framework,
			Kind:                   frontend.Kind,
			DependsOn:              slices.Clone(frontend.DependsOn),
			DependsOnDeclared:      frontend.DependsOnDeclared,
			Responsibility:         frontend.Responsibility,
			ResponsibilityDeclared: frontend.ResponsibilityDeclared,
			ADRs:                   slices.Clone(frontend.ADRs),
		})
	}
	for _, external := range r.ExternalSystems {
		rel.ExternalSystems = append(rel.ExternalSystems, docs.RelationExternalSystem{
			Name:        external.Name,
			Kind:        external.Kind,
			Description: external.Description,
		})
	}
	for _, entry := range r.DataOwnership {
		rel.DataOwnership = append(rel.DataOwnership, docs.RelationDataOwnership{
			Subject:     entry.Subject,
			Owner:       entry.Owner,
			Description: entry.Description,
		})
	}
	maps.Copy(rel.Policies, r.Policies)
	return rel
}
