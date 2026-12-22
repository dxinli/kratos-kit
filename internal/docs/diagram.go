package docs

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type diagramNodeSpec struct {
	prefix string
	name   string
	label  string
	shape  string
}

type diagramNode struct {
	id    string
	label string
	shape string
}

type diagramGroup struct {
	id    string
	label string
	nodes []diagramNode
}

type diagramEdge struct {
	from  string
	to    string
	label string
	arrow string
}

var mermaidLabelEscaper = strings.NewReplacer(
	"\\", "#92;",
	"#", "#35;",
	"\"", "#quot;",
	"<", "#lt;",
	">", "#gt;",
	"\n", " ",
	"\r", " ",
)

// escapeMermaidLabel escapes user data for a quoted Mermaid node label using
// Mermaid entity codes, so raw quotes, angle brackets and backslashes never
// reach the diagram.
func escapeMermaidLabel(value string) string {
	return mermaidLabelEscaper.Replace(value)
}

func normalizeNodeID(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "_"
	}
	return b.String()
}

func specKey(prefix, name string) string {
	return prefix + "\x00" + name
}

// assignDiagramNodes sorts specs by object name and assigns deterministic node
// IDs (fixed prefix + normalized name, with a stable suffix on collision). It
// returns the rendered nodes in sorted order and an ID lookup keyed by
// prefix+name.
func assignDiagramNodes(specs []diagramNodeSpec) ([]diagramNode, map[string]string) {
	ordered := slices.Clone(specs)
	slices.SortStableFunc(ordered, func(a, b diagramNodeSpec) int {
		if c := strings.Compare(a.name, b.name); c != 0 {
			return c
		}
		if c := strings.Compare(a.prefix, b.prefix); c != 0 {
			return c
		}
		return strings.Compare(a.label, b.label)
	})
	used := map[string]bool{}
	nodes := make([]diagramNode, 0, len(ordered))
	ids := make(map[string]string, len(ordered))
	for _, spec := range ordered {
		base := spec.prefix + normalizeNodeID(spec.name)
		id := base
		if used[id] {
			for n := 2; ; n++ {
				candidate := base + "_" + strconv.Itoa(n)
				if !used[candidate] {
					id = candidate
					break
				}
			}
		}
		used[id] = true
		nodes = append(nodes, diagramNode{id: id, label: spec.label, shape: spec.shape})
		ids[specKey(spec.prefix, spec.name)] = id
	}
	return nodes, ids
}

// buildArchitectureDiagram renders the deterministic Mermaid architecture
// diagram from metadata apps, blueprint relations and the component catalog.
func buildArchitectureDiagram(
	model TemplateModel,
	relApps map[string]RelationApp,
	relFrontends map[string]RelationFrontend,
	isDataComponent func(string) bool,
) string {
	var frontendSpecs, interfaceSpecs, serviceSpecs, infraSpecs []diagramNodeSpec
	for _, frontend := range model.Frontends {
		label := escapeMermaidLabel(frontend.Name) + "<br/>" +
			escapeMermaidLabel(frontend.Framework) + " / " + escapeMermaidLabel(frontend.Kind)
		frontendSpecs = append(frontendSpecs, diagramNodeSpec{
			prefix: "fe_", name: frontend.Name, label: label, shape: "rect",
		})
	}
	for _, app := range model.Applications {
		name := escapeMermaidLabel(app.Name)
		switch app.Layer {
		case "interface":
			interfaceSpecs = append(interfaceSpecs, diagramNodeSpec{
				prefix: "if_",
				name:   app.Name,
				label:  name + "<br/>:" + strconv.Itoa(app.Port),
				shape:  "rect",
			})
		default:
			serviceSpecs = append(serviceSpecs, diagramNodeSpec{
				prefix: "svc_",
				name:   app.Name,
				label:  name + "<br/>" + escapeMermaidLabel(app.Layer) + " :" + strconv.Itoa(app.Port),
				shape:  "rect",
			})
		}
	}
	dataComponents := map[string]bool{}
	for _, app := range model.Applications {
		for _, comp := range app.Components {
			if isDataComponent(comp) {
				dataComponents[comp] = true
			}
		}
	}
	for name := range dataComponents {
		infraSpecs = append(infraSpecs, diagramNodeSpec{
			prefix: "comp_",
			name:   name,
			label:  escapeMermaidLabel(name),
			shape:  "cylinder",
		})
	}
	for _, external := range model.ExternalSystems {
		label := escapeMermaidLabel(external.Name)
		if external.Kind != "" {
			label += "<br/>" + escapeMermaidLabel(external.Kind)
		}
		infraSpecs = append(infraSpecs, diagramNodeSpec{
			prefix: "ext_",
			name:   external.Name,
			label:  label,
			shape:  "rect",
		})
	}

	frontendNodes, frontendIDs := assignDiagramNodes(frontendSpecs)
	interfaceNodes, interfaceIDs := assignDiagramNodes(interfaceSpecs)
	serviceNodes, serviceIDs := assignDiagramNodes(serviceSpecs)
	infraNodes, infraIDs := assignDiagramNodes(infraSpecs)

	appID := map[string]string{}
	for _, app := range model.Applications {
		if app.Layer == "interface" {
			appID[app.Name] = interfaceIDs[specKey("if_", app.Name)]
		} else {
			appID[app.Name] = serviceIDs[specKey("svc_", app.Name)]
		}
	}

	var edges []diagramEdge
	seenEdges := map[diagramEdge]bool{}
	addEdge := func(from, to, label, arrow string) {
		if from == "" || to == "" {
			return
		}
		edge := diagramEdge{from: from, to: to, label: label, arrow: arrow}
		if seenEdges[edge] {
			return
		}
		seenEdges[edge] = true
		edges = append(edges, edge)
	}
	for _, frontend := range model.Frontends {
		rel, ok := relFrontends[frontend.Name]
		if !ok || !rel.DependsOnDeclared {
			continue
		}
		from := frontendIDs[specKey("fe_", frontend.Name)]
		for _, dep := range sortedStrings(rel.DependsOn) {
			addEdge(from, appID[dep], "依赖", "-->")
		}
	}
	for _, app := range model.Applications {
		from := appID[app.Name]
		rel, hasRel := relApps[app.Name]
		if hasRel && rel.DependsOnDeclared {
			for _, dep := range sortedStrings(rel.DependsOn) {
				addEdge(from, appID[dep], "依赖", "-->")
			}
		}
		for _, comp := range app.Components {
			if !isDataComponent(comp) {
				continue
			}
			addEdge(from, infraIDs[specKey("comp_", comp)], "组件", "-.->")
		}
		if hasRel {
			for _, external := range sortedStrings(rel.ExternalDeps) {
				addEdge(from, infraIDs[specKey("ext_", external)], "依赖", "-->")
			}
		}
	}
	slices.SortStableFunc(edges, func(a, b diagramEdge) int {
		if c := strings.Compare(a.from, b.from); c != 0 {
			return c
		}
		if c := strings.Compare(a.to, b.to); c != 0 {
			return c
		}
		return strings.Compare(a.label, b.label)
	})

	var todoObjects []string
	for _, app := range model.Applications {
		rel, ok := relApps[app.Name]
		if !ok || !rel.DependsOnDeclared {
			todoObjects = append(todoObjects, app.Name)
		}
	}
	for _, frontend := range model.Frontends {
		rel, ok := relFrontends[frontend.Name]
		if !ok || !rel.DependsOnDeclared {
			todoObjects = append(todoObjects, frontend.Name)
		}
	}
	slices.Sort(todoObjects)

	groups := []diagramGroup{
		{id: "frontends", label: "前端", nodes: frontendNodes},
		{id: "interfaces", label: "接入层 interface", nodes: interfaceNodes},
		{id: "services", label: "领域服务 service / admin", nodes: serviceNodes},
		{id: "infra", label: "数据组件与外部系统", nodes: infraNodes},
	}
	lines := []string{"flowchart LR"}
	for _, group := range groups {
		if len(group.nodes) == 0 {
			continue
		}
		lines = append(lines, "  subgraph "+group.id+"["+group.label+"]")
		for _, node := range group.nodes {
			if node.shape == "cylinder" {
				lines = append(lines, fmt.Sprintf("    %s[(\"%s\")]", node.id, node.label))
			} else {
				lines = append(lines, fmt.Sprintf("    %s[\"%s\"]", node.id, node.label))
			}
		}
		lines = append(lines, "  end")
	}
	for _, edge := range edges {
		lines = append(lines, fmt.Sprintf("  %s %s|\"%s\"| %s", edge.from, edge.arrow, edge.label, edge.to))
	}
	for _, object := range todoObjects {
		name := strings.NewReplacer("\n", " ", "\r", " ").Replace(object)
		lines = append(lines, "  %% TODO: "+name+" 调用关系未在 blueprint 声明")
	}
	return strings.Join(lines, "\n")
}
