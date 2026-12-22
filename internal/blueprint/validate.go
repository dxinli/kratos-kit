package blueprint

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/preset"
	"github.com/dxinli/kratos-kit/internal/rulepack"
)

var adrRefRegexp = regexp.MustCompile(`^[0-9]{4}(-[a-z0-9]+(-[a-z0-9]+)*)?$`)

type appState struct {
	src        *parsedApp
	port       int
	portOK     bool
	components []string
	closure    []string
	compOK     bool
}

func validateDocument(doc *document, presetResult *preset.Result, catalog component.Catalog, adrDir string) (*Result, []ValidationError) {
	p := &parser{}
	srcApps := effectiveApps(doc, presetResult)
	states := make([]*appState, len(srcApps))
	for i, a := range srcApps {
		states[i] = &appState{src: a, components: []string{}, closure: []string{}}
	}

	appByName := map[string]int{}
	usedNames := map[string]string{}
	registerName := func(path, name string) {
		if prev, ok := usedNames[name]; ok {
			p.add(path, "duplicate_name", "name %q is already used by %s", name, prev)
			return
		}
		usedNames[name] = path
	}
	for i, a := range srcApps {
		if a.nameOK {
			registerName(fmt.Sprintf("app[%d].name", i), a.name)
			if _, ok := appByName[a.name]; !ok {
				appByName[a.name] = i
			}
		}
	}
	for i, f := range doc.frontends {
		if f.nameOK {
			registerName(fmt.Sprintf("frontend[%d].name", i), f.name)
		}
	}
	for i, e := range doc.externals {
		if e.nameOK {
			registerName(fmt.Sprintf("external_system[%d].name", i), e.name)
		}
	}

	subjects := map[string]int{}
	for i, o := range doc.ownership {
		if o.subject == "" {
			continue
		}
		if prev, dup := subjects[o.subject]; dup {
			p.add(fmt.Sprintf("data_ownership[%d].subject", i), "duplicate_name",
				"data ownership subject %q is already declared at data_ownership[%d]", o.subject, prev)
			continue
		}
		subjects[o.subject] = i
	}

	// Ports: explicit or preset profile default, globally unique.
	portOwners := map[int]string{}
	for i, st := range states {
		a := st.src
		if a.portPresent {
			if a.portOK {
				st.port = a.port
				st.portOK = true
			}
		} else if a.layerOK && presetResult != nil {
			port := presetResult.Definition.Profiles[a.layer].Port
			if port <= 0 {
				if a.layer == "interface" {
					port = 8080
				} else {
					port = 9000
				}
			}
			if port >= 1 && port <= 65535 {
				st.port = port
				st.portOK = true
			}
		}
		if !st.portOK {
			continue
		}
		if owner, dup := portOwners[st.port]; dup {
			p.add(fmt.Sprintf("app[%d].port", i), "port_conflict",
				"port %d is already used by app %q", st.port, owner)
			continue
		}
		portOwners[st.port] = a.name
	}

	// Components: validate every entry, then resolve the DAG closure once.
	for i, st := range states {
		a := st.src
		var declared []string
		var declaredValid []bool
		switch {
		case a.componentsPresent:
			if !a.componentsFieldOK {
				continue
			}
			declared = a.components
			declaredValid = a.componentsValid
		case a.layerOK && presetResult != nil:
			declared = slices.Clone(presetResult.Definition.Profiles[a.layer].Components)
			declaredValid = make([]bool, len(declared))
			for j := range declaredValid {
				declaredValid[j] = true
			}
		default:
			continue
		}
		compErr := false
		seen := map[string]int{}
		effective := make([]string, 0, len(declared))
		for j, name := range declared {
			path := fmt.Sprintf("app[%d].components[%d]", i, j)
			if j < len(declaredValid) && !declaredValid[j] {
				compErr = true
				continue
			}
			if name == "" {
				p.add(path, "schema_invalid", "component name must not be empty")
				compErr = true
				continue
			}
			if prev, dup := seen[name]; dup {
				p.add(path, "duplicate_component", "component %q is already listed at app[%d].components[%d]", name, i, prev)
				compErr = true
				continue
			}
			seen[name] = j
			if catalog == nil {
				p.add(path, "schema_invalid", "component catalog is unavailable")
				compErr = true
				continue
			}
			manifest, err := catalog.Manifest(name)
			if err != nil {
				p.add(path, "unknown_component", "component %q is not in the component catalog", name)
				compErr = true
				continue
			}
			if a.layerOK && !slices.Contains(manifest.Layers, a.layer) {
				p.add(path, "component_layer_mismatch", "component %q is not allowed in layer %q (allowed: %s)",
					name, a.layer, strings.Join(manifest.Layers, ", "))
				compErr = true
				continue
			}
			effective = append(effective, name)
		}
		st.components = effective
		if st.components == nil {
			st.components = []string{}
		}
		if compErr || !a.layerOK || catalog == nil {
			continue
		}
		if len(effective) == 0 {
			st.compOK = true
			continue
		}
		manifests, err := component.Resolve(effective, a.layer, catalog)
		if err != nil {
			addResolveError(p, i, err)
			continue
		}
		closure := make([]string, 0, len(manifests))
		for _, manifest := range manifests {
			closure = append(closure, manifest.Name)
		}
		st.closure = closure
		st.compOK = true
	}

	// App dependencies, including direction, existence, duplicates and cycles.
	externalNames := map[string]bool{}
	for _, e := range doc.externals {
		if e.nameOK {
			externalNames[e.name] = true
		}
	}
	adj := make([][]int, len(srcApps))
	edgeSeen := make([]map[int]bool, len(srcApps))
	addEdge := func(from, to int) {
		if edgeSeen[from] == nil {
			edgeSeen[from] = map[int]bool{}
		}
		if edgeSeen[from][to] {
			return
		}
		edgeSeen[from][to] = true
		adj[from] = append(adj[from], to)
	}
	for i, st := range states {
		a := st.src
		if a.dependsOnDeclared && a.dependsOnFieldOK {
			seen := map[string]int{}
			for j, dep := range a.dependsOn {
				path := fmt.Sprintf("app[%d].depends_on[%d]", i, j)
				if j < len(a.dependsOnValid) && !a.dependsOnValid[j] {
					continue
				}
				if dep == "" {
					p.add(path, "schema_invalid", "dependency name must not be empty")
					continue
				}
				if dep == a.name {
					p.add(path, "dependency_cycle", "app %q cannot depend on itself", a.name)
					continue
				}
				if prev, dup := seen[dep]; dup {
					p.add(path, "duplicate_reference", "dependency %q is already listed at app[%d].depends_on[%d]", dep, i, prev)
					continue
				}
				seen[dep] = j
				targetIdx, exists := appByName[dep]
				if !exists {
					p.add(path, "dangling_reference", "depends_on references unknown app %q", dep)
				}
				if !a.layerOK {
					if exists {
						addEdge(i, targetIdx)
					}
					continue
				}
				if a.layer != "interface" {
					p.add(path, "invalid_dependency", "app %q with layer %q cannot declare depends_on; only interface apps may depend on service or admin apps", a.name, a.layer)
					if exists {
						addEdge(i, targetIdx)
					}
					continue
				}
				if !exists {
					continue
				}
				target := srcApps[targetIdx]
				if target.layerOK && target.layer != "service" && target.layer != "admin" {
					p.add(path, "invalid_dependency", "app %q cannot depend on %s app %q; interface apps may only depend on service or admin apps", a.name, target.layer, dep)
				}
				addEdge(i, targetIdx)
			}
		}
		if a.externalDepsFieldOK {
			seen := map[string]int{}
			for j, dep := range a.externalDeps {
				path := fmt.Sprintf("app[%d].external_deps[%d]", i, j)
				if j < len(a.externalDepsValid) && !a.externalDepsValid[j] {
					continue
				}
				if dep == "" {
					p.add(path, "schema_invalid", "external dependency name must not be empty")
					continue
				}
				if prev, dup := seen[dep]; dup {
					p.add(path, "duplicate_reference", "external dependency %q is already listed at app[%d].external_deps[%d]", dep, i, prev)
					continue
				}
				seen[dep] = j
				if !externalNames[dep] {
					p.add(path, "dangling_reference", "external_deps references unknown external system %q", dep)
				}
			}
		}
		if a.dataOwnershipFieldOK {
			seen := map[string]int{}
			for j, subject := range a.dataOwnership {
				path := fmt.Sprintf("app[%d].data_ownership[%d]", i, j)
				if j < len(a.dataOwnershipValid) && !a.dataOwnershipValid[j] {
					continue
				}
				if subject == "" {
					p.add(path, "schema_invalid", "data ownership subject must not be empty")
					continue
				}
				if prev, dup := seen[subject]; dup {
					p.add(path, "duplicate_reference", "data ownership %q is already listed at app[%d].data_ownership[%d]", subject, i, prev)
					continue
				}
				seen[subject] = j
			}
		}
	}

	for _, cyc := range detectCycles(srcApps, adj) {
		labels := make([]string, 0, len(cyc)+1)
		for _, idx := range cyc {
			labels = append(labels, srcApps[idx].name)
		}
		labels = append(labels, srcApps[cyc[0]].name)
		p.add(fmt.Sprintf("app[%d].depends_on", cyc[0]), "dependency_cycle", "dependency cycle: %s", strings.Join(labels, " -> "))
	}

	// Frontend dependencies only target declared interface apps.
	for i, f := range doc.frontends {
		if !f.dependsOnDeclared || !f.dependsOnFieldOK {
			continue
		}
		seen := map[string]int{}
		for j, dep := range f.dependsOn {
			path := fmt.Sprintf("frontend[%d].depends_on[%d]", i, j)
			if j < len(f.dependsOnValid) && !f.dependsOnValid[j] {
				continue
			}
			if dep == "" {
				p.add(path, "schema_invalid", "dependency name must not be empty")
				continue
			}
			if prev, dup := seen[dep]; dup {
				p.add(path, "duplicate_reference", "dependency %q is already listed at frontend[%d].depends_on[%d]", dep, i, prev)
				continue
			}
			seen[dep] = j
			targetIdx, exists := appByName[dep]
			if !exists {
				p.add(path, "dangling_reference", "frontend depends_on references unknown app %q", dep)
				continue
			}
			target := srcApps[targetIdx]
			if target.layerOK && target.layer != "interface" {
				p.add(path, "invalid_dependency", "frontend %q may only depend on interface apps; %q is %s", f.name, dep, target.layer)
			}
		}
	}

	// Data ownership owner references.
	for i, o := range doc.ownership {
		if o.owner == "" {
			continue
		}
		if _, ok := appByName[o.owner]; !ok {
			p.add(fmt.Sprintf("data_ownership[%d].owner", i), "dangling_reference",
				"data ownership owner %q is not a declared app", o.owner)
		}
	}

	// ADR references.
	adrIdx := adrIndex{dir: adrDir}
	adrLoaded := false
	loadADR := func() adrIndex {
		if !adrLoaded {
			adrIdx = loadADRIndex(adrDir)
			adrLoaded = true
		}
		return adrIdx
	}
	for i, st := range states {
		validateADRList(p, st.src.adrs, st.src.adrsValid, st.src.adrsFieldOK,
			fmt.Sprintf("app[%d]", i), loadADR)
	}
	for i, f := range doc.frontends {
		validateADRList(p, f.adrs, f.adrsValid, f.adrsFieldOK,
			fmt.Sprintf("frontend[%d]", i), loadADR)
	}

	// Policy overrides must exist in the preset and keep the value type.
	if presetResult != nil {
		keys := make([]string, 0, len(doc.policies))
		for key := range doc.policies {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			value := doc.policies[key]
			path := "policies." + key
			presetValue, ok := presetResult.Policies[key]
			if !ok {
				p.add(path, "invalid_policy_override", "policy %q is not defined in preset %q", key, presetResult.Name)
				continue
			}
			if policyKind(presetValue) != policyKind(value) {
				p.add(path, "invalid_policy_override", "policy %q type %s does not match preset type %s",
					key, policyKind(value), policyKind(presetValue))
			}
		}
	}

	result := &Result{
		Preset:          presetResult,
		Apps:            make([]App, len(states)),
		Frontends:       make([]Frontend, len(doc.frontends)),
		ExternalSystems: make([]ExternalSystem, len(doc.externals)),
		DataOwnership:   make([]DataOwnership, len(doc.ownership)),
		Policies:        map[string]any{},
		Warnings:        []string{},
	}
	for i, st := range states {
		a := st.src
		result.Apps[i] = App{
			Name:                   a.name,
			Layer:                  a.layer,
			Port:                   st.port,
			Components:             nonNil(slices.Clone(st.components)),
			ComponentClosure:       nonNil(slices.Clone(st.closure)),
			DependsOn:              nonNil(slices.Clone(a.dependsOn)),
			DependsOnDeclared:      a.dependsOnDeclared,
			ExternalDeps:           nonNil(slices.Clone(a.externalDeps)),
			Responsibility:         a.responsibility,
			ResponsibilityDeclared: a.responsibilityDeclared,
			DataOwnership:          nonNil(slices.Clone(a.dataOwnership)),
			ADRs:                   nonNil(slices.Clone(a.adrs)),
		}
	}
	for i, f := range doc.frontends {
		result.Frontends[i] = Frontend{
			Name:                   f.name,
			Framework:              f.framework,
			Kind:                   f.kind,
			DependsOn:              nonNil(slices.Clone(f.dependsOn)),
			DependsOnDeclared:      f.dependsOnDeclared,
			Responsibility:         f.responsibility,
			ResponsibilityDeclared: f.responsibilityDeclared,
			ADRs:                   nonNil(slices.Clone(f.adrs)),
		}
	}
	for i, e := range doc.externals {
		result.ExternalSystems[i] = ExternalSystem{Name: e.name, Kind: e.kind, Description: e.description}
	}
	for i, o := range doc.ownership {
		result.DataOwnership[i] = DataOwnership{Subject: o.subject, Owner: o.owner, Description: o.description}
	}
	if presetResult != nil {
		maps.Copy(result.Policies, presetResult.Policies)
		for key, value := range doc.policies {
			if presetValue, ok := presetResult.Policies[key]; ok && policyKind(presetValue) == policyKind(value) {
				result.Policies[key] = value
			}
		}
	} else {
		maps.Copy(result.Policies, doc.policies)
	}

	packs, err := derivePacks(states, presetResult, catalog)
	if err != nil {
		p.add("packs", "invalid_preset", "%v", err)
	}
	result.Packs = nonNil(packs)
	return result, p.errors
}

func effectiveApps(doc *document, presetResult *preset.Result) []*parsedApp {
	if len(doc.apps) > 0 {
		return doc.apps
	}
	if presetResult == nil || len(presetResult.Apps) == 0 {
		return nil
	}
	out := make([]*parsedApp, 0, len(presetResult.Apps))
	for _, pa := range presetResult.Apps {
		components := slices.Clone(pa.Components)
		if components == nil {
			components = []string{}
		}
		componentsValid := make([]bool, len(components))
		for i := range componentsValid {
			componentsValid[i] = true
		}
		depends := slices.Clone(pa.DependsOn)
		if depends == nil {
			depends = []string{}
		}
		dependsValid := make([]bool, len(depends))
		for i := range dependsValid {
			dependsValid[i] = true
		}
		out = append(out, &parsedApp{
			name:                   pa.Name,
			nameOK:                 naming.ValidName(pa.Name),
			layer:                  pa.Layer,
			layerOK:                slices.Contains(validLayers, pa.Layer),
			portPresent:            true,
			port:                   pa.Port,
			portOK:                 pa.Port >= 1 && pa.Port <= 65535,
			componentsPresent:      true,
			components:             components,
			componentsValid:        componentsValid,
			componentsFieldOK:      true,
			dependsOnDeclared:      true,
			dependsOn:              depends,
			dependsOnValid:         dependsValid,
			dependsOnFieldOK:       true,
			externalDepsFieldOK:    true,
			responsibility:         pa.Responsibility,
			responsibilityDeclared: pa.Responsibility != "",
			dataOwnershipFieldOK:   true,
			adrsFieldOK:            true,
		})
	}
	return out
}

func addResolveError(p *parser, appIdx int, err error) {
	path := fmt.Sprintf("app[%d].components", appIdx)
	if re, ok := errors.AsType[*component.ResolveError](err); ok {
		switch re.Kind {
		case component.ResolveUnknown:
			p.add(path, "unknown_component", "%s", re.Error())
		case component.ResolveLayer:
			p.add(path, "component_layer_mismatch", "%s", re.Error())
		case component.ResolveCycle:
			p.add(path, "dependency_cycle", "%s", re.Error())
		default:
			p.add(path, "schema_invalid", "%s", re.Error())
		}
		return
	}
	p.add(path, "schema_invalid", "resolve components: %v", err)
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

type adrIndex struct {
	dir       string
	available bool
	names     []string
}

func loadADRIndex(dir string) adrIndex {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return adrIndex{dir: dir, available: false}
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".md") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return adrIndex{dir: dir, available: true, names: names}
}

func (idx adrIndex) contains(ref string) bool {
	for _, name := range idx.names {
		stem := strings.TrimSuffix(name, ".md")
		if stem == ref {
			return true
		}
		if !strings.Contains(ref, "-") && strings.HasPrefix(stem, ref) {
			rest := stem[len(ref):]
			if rest == "" || strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "_") {
				return true
			}
		}
	}
	return false
}

func validateADRList(p *parser, refs []string, validFlags []bool, fieldOK bool, base string, loadADR func() adrIndex) {
	if !fieldOK {
		return
	}
	seen := map[string]int{}
	for j, ref := range refs {
		path := fmt.Sprintf("%s.adrs[%d]", base, j)
		if j < len(validFlags) && !validFlags[j] {
			continue
		}
		if ref == "" {
			p.add(path, "invalid_adr_reference", "ADR reference must not be empty")
			continue
		}
		if prev, dup := seen[ref]; dup {
			p.add(path, "duplicate_reference", "ADR reference %q is already listed at %s.adrs[%d]", ref, base, prev)
			continue
		}
		seen[ref] = j
		if !adrRefRegexp.MatchString(ref) {
			p.add(path, "invalid_adr_reference", "ADR reference %q must be 4 digits or <4 digits>-<slug>", ref)
			continue
		}
		idx := loadADR()
		if !idx.available || !idx.contains(ref) {
			message := fmt.Sprintf("ADR reference %q was not found in %s", ref, filepath.ToSlash(idx.dir))
			if !idx.available {
				message = fmt.Sprintf("ADR reference %q cannot be resolved: ADR directory %s does not exist", ref, filepath.ToSlash(idx.dir))
			}
			p.add(path, "dangling_reference", "%s", message)
		}
	}
}

func derivePacks(states []*appState, presetResult *preset.Result, catalog component.Catalog) ([]string, error) {
	var componentPacks []string
	var layers []string
	seenComp := map[string]bool{}
	addComp := func(name string) error {
		if seenComp[name] || catalog == nil {
			return nil
		}
		seenComp[name] = true
		m, err := catalog.Manifest(name)
		if err != nil {
			return fmt.Errorf("load component %q: %v", name, err)
		}
		componentPacks = append(componentPacks, m.RulePacks...)
		return nil
	}
	for _, st := range states {
		if st.src.layerOK {
			layers = append(layers, st.src.layer)
		}
		names := st.closure
		if len(names) == 0 {
			names = st.components
		}
		for _, name := range names {
			if err := addComp(name); err != nil {
				return nil, err
			}
		}
	}
	var extra []string
	if presetResult != nil {
		extra = presetResult.ExtraPacks
	}
	return rulepack.Derive(componentPacks, layers, extra)
}

// detectCycles returns the canonical dependency cycles reachable from the app
// dependency edges. Each cycle is rotated to start at its lexicographically
// smallest app name; the closing edge points back to index zero.
func detectCycles(apps []*parsedApp, adj [][]int) [][]int {
	n := len(adj)
	state := make([]int, n)
	stack := make([]int, 0, n)
	pos := make([]int, n)
	for i := range pos {
		pos[i] = -1
	}
	seenKeys := map[string]bool{}
	var cycles [][]int
	var visit func(v int)
	visit = func(v int) {
		state[v] = 1
		pos[v] = len(stack)
		stack = append(stack, v)
		for _, w := range adj[v] {
			switch state[w] {
			case 0:
				visit(w)
			case 1:
				cyc := slices.Clone(stack[pos[w]:])
				cyc = canonicalCycle(cyc, apps)
				key := cycleKey(cyc, apps)
				if !seenKeys[key] {
					seenKeys[key] = true
					cycles = append(cycles, cyc)
				}
			}
		}
		stack = stack[:len(stack)-1]
		pos[v] = -1
		state[v] = 2
	}
	for i := range n {
		if state[i] == 0 {
			visit(i)
		}
	}
	return cycles
}

func canonicalCycle(cyc []int, apps []*parsedApp) []int {
	if len(cyc) == 0 {
		return cyc
	}
	start := 0
	for i := 1; i < len(cyc); i++ {
		if cycleNodeLess(apps, cyc[i], cyc[start]) {
			start = i
		}
	}
	out := make([]int, 0, len(cyc))
	out = append(out, cyc[start:]...)
	out = append(out, cyc[:start]...)
	return out
}

func cycleNodeLess(apps []*parsedApp, a, b int) bool {
	if apps[a].name != apps[b].name {
		return apps[a].name < apps[b].name
	}
	return a < b
}

func cycleKey(cyc []int, apps []*parsedApp) string {
	names := make([]string, len(cyc))
	for i, idx := range cyc {
		names[i] = apps[idx].name
	}
	return strings.Join(names, "->")
}
