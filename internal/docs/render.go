package docs

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/dxinli/kratos-kit/internal/adr"
	"github.com/dxinli/kratos-kit/internal/component"
	"github.com/dxinli/kratos-kit/internal/layout"
	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/rulepack"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

const (
	todoResponsibility = "TODO: 职责未在 blueprint 声明"
	todoRelations      = "TODO: 调用关系未在 blueprint 声明"
	todoOwnership      = "TODO: 数据所有权未在 blueprint 声明"
	todoADR            = "TODO: 未关联 ADR"
	todoFrontendDep    = "TODO: 前端依赖未在 blueprint 声明"
)

const fallbackADRReadme = `# ADR

项目决策记录：记录难以回退的架构/工程决策及取舍，需要时新增；触发条件、格式与状态见
` + "`docs/agents/rules/adr.md`" + `。

正式 ADR 命名为 ` + "`docs/adr/<4 位数字>-<slug>.md`" + `，首行提供最小 YAML frontmatter，
正文自由；模板见 ` + "`_template.md`" + `（模板不视为正式 ADR）。
`

const fallbackADRTemplate = `---
id: "0000"
title: "决策标题"
status: proposed
scope: ["scope"]
supersedes: []
---

## 背景与问题

## 决策

## 取舍

## 影响
`

// Render synthesizes all managed consumer documents deterministically in
// memory. Callers decide which files to write according to their action plan.
func Render(input Input) ([]RenderedFile, error) {
	sources := &layoutSources{root: input.LayoutRoot}
	defer sources.cleanup()

	manifestCache := map[string]component.Manifest{}
	manifestFor := func(name string) (component.Manifest, bool) {
		if cached, ok := manifestCache[name]; ok {
			return cached, true
		}
		if input.Catalog == nil {
			return component.Manifest{}, false
		}
		manifest, err := input.Catalog.Manifest(name)
		if err != nil {
			return component.Manifest{}, false
		}
		manifestCache[name] = manifest
		return manifest, true
	}

	adrDir := input.ADRDir
	if adrDir == "" && input.ProjectRoot != "" {
		adrDir = filepath.Join(input.ProjectRoot, "docs", "adr")
	}
	adrs := loadADRIndex(adrDir)

	relApps := make(map[string]RelationApp, len(input.Relations.Apps))
	for _, app := range input.Relations.Apps {
		relApps[app.Name] = app
	}

	apps := orderMetadataApps(input.Apps)
	policies := effectivePolicies(input)
	model := TemplateModel{
		ProjectName:   input.Project.Name,
		Module:        input.Module,
		Blueprint:     input.Relations.Present,
		Applications:  make([]TemplateApp, 0, len(apps)),
		Packs:         sortPacks(input.Packs),
		Policies:      templatePolicies(policies),
		DataOwnership: templateDataOwnership(input.Relations, apps),
	}
	if model.ProjectName == "" {
		model.ProjectName = filepath.Base(input.ProjectRoot)
	}
	model.Name = model.ProjectName
	model.Project = TemplateProject{Name: model.ProjectName, Module: model.Module}
	model.HasBlueprint = model.Blueprint

	adrRefSet := map[string]bool{}
	for _, app := range apps {
		rel, hasRel := relApps[app.Name]
		components := sortedComponentNames(app)
		appModel := TemplateApp{
			Name:           app.Name,
			Layer:          app.Layer,
			Port:           app.Port,
			Path:           "app/" + app.Layer + "/" + app.Name,
			Transport:      transportForLayer(app.Layer),
			Components:     components,
			ConfigSections: appConfigSections(app, rel, hasRel, manifestFor),
		}
		if hasRel && rel.ResponsibilityDeclared && strings.TrimSpace(rel.Responsibility) != "" {
			appModel.Responsibility = rel.Responsibility
		} else {
			appModel.Responsibility = todoResponsibility
		}
		if hasRel && rel.DependsOnDeclared {
			appModel.DependsOn = sortedStrings(rel.DependsOn)
			if len(appModel.DependsOn) == 0 {
				appModel.DependsOnText = "无"
			} else {
				appModel.DependsOnText = strings.Join(appModel.DependsOn, ", ")
			}
		} else {
			appModel.DependsOnText = todoRelations
		}
		subjects := appDataSubjects(app.Name, rel, hasRel, input.Relations)
		appModel.DataOwnership = subjects
		if len(subjects) == 0 {
			appModel.DataOwnershipText = todoOwnership
		} else {
			appModel.DataOwnershipText = strings.Join(subjects, ", ")
		}
		var refs []string
		if hasRel && len(rel.ADRs) > 0 {
			refs = sortedStrings(rel.ADRs)
			for _, ref := range refs {
				adrRefSet[ref] = true
				appModel.ADRs = append(appModel.ADRs, ref)
			}
		}
		appModel.ADRText = adrText(refs, adrs)
		model.Applications = append(model.Applications, appModel)
	}

	frontends := slices.Clone(input.Relations.Frontends)
	slices.SortFunc(frontends, func(a, b RelationFrontend) int { return strings.Compare(a.Name, b.Name) })
	model.Frontends = make([]TemplateFrontend, 0, len(frontends))
	for _, frontend := range frontends {
		item := TemplateFrontend{
			Name:      frontend.Name,
			Framework: frontend.Framework,
			Kind:      frontend.Kind,
		}
		if frontend.ResponsibilityDeclared && strings.TrimSpace(frontend.Responsibility) != "" {
			item.Responsibility = frontend.Responsibility
		} else {
			item.Responsibility = todoResponsibility
		}
		if frontend.DependsOnDeclared {
			item.DependsOn = sortedStrings(frontend.DependsOn)
			if len(item.DependsOn) == 0 {
				item.DependsOnText = "无"
				item.ContractText = "无"
			} else {
				item.DependsOnText = strings.Join(item.DependsOn, ", ")
				parts := make([]string, 0, len(item.DependsOn))
				for _, dep := range item.DependsOn {
					parts = append(parts, fmt.Sprintf("`%s` → `%s` → `api/%s/v1/*.proto`", frontend.Name, dep, dep))
				}
				item.ContractText = strings.Join(parts, "; ")
			}
		} else {
			item.DependsOnText = todoFrontendDep
			item.ContractText = todoFrontendDep
		}
		var refs []string
		if len(frontend.ADRs) > 0 {
			refs = sortedStrings(frontend.ADRs)
			for _, ref := range refs {
				adrRefSet[ref] = true
				item.ADRs = append(item.ADRs, ref)
			}
		}
		item.ADRText = adrText(refs, adrs)
		model.Frontends = append(model.Frontends, item)
	}

	externals := slices.Clone(input.Relations.ExternalSystems)
	slices.SortFunc(externals, func(a, b RelationExternalSystem) int { return strings.Compare(a.Name, b.Name) })
	model.ExternalSystems = make([]TemplateExternalSystem, 0, len(externals))
	for _, external := range externals {
		desc := external.Description
		if strings.TrimSpace(desc) == "" {
			desc = todoResponsibility
		}
		model.ExternalSystems = append(model.ExternalSystems, TemplateExternalSystem{
			Name:        external.Name,
			Kind:        external.Kind,
			Description: desc,
		})
	}

	for _, app := range model.Applications {
		model.ConfigSections = append(model.ConfigSections, TemplateConfigSection{
			App:      app.Name,
			Sections: app.ConfigSections,
			Text:     codeList(app.ConfigSections),
		})
	}

	model.Components = componentSummary(apps, manifestFor)
	model.ADRReferences = buildADRReferences(adrRefSet, adrs)
	model.ADRs = model.ADRReferences
	model.Apps = model.Applications
	model.Externals = model.ExternalSystems
	model.Ownership = model.DataOwnership
	model.Topology = buildTopology(model, relApps)
	relFrontends := make(map[string]RelationFrontend, len(input.Relations.Frontends))
	for _, frontend := range input.Relations.Frontends {
		relFrontends[frontend.Name] = frontend
	}
	isDataComponent := func(name string) bool {
		if manifest, ok := manifestFor(name); ok {
			return manifest.Category == "data"
		}
		return name == "postgres" || name == "redis" || name == "rocketmq"
	}
	model.ArchitectureDiagram = buildArchitectureDiagram(model, relApps, relFrontends, isDataComponent)

	codingRaw, err := sources.read("docs/agents/rules/coding.md")
	if err != nil {
		return nil, &RenderError{Code: "core_docs_missing", Message: "read core coding rules: " + err.Error(), Err: err}
	}
	engineeringRaw, err := sources.read("docs/agents/rules/engineering.md")
	if err != nil {
		return nil, &RenderError{Code: "core_docs_missing", Message: "read core engineering rules: " + err.Error(), Err: err}
	}
	adrRuleRaw, err := sources.read("docs/agents/rules/adr.md")
	if err != nil {
		return nil, &RenderError{Code: "core_docs_missing", Message: "read core ADR rules: " + err.Error(), Err: err}
	}
	adrReadmeRaw, ok, err := sources.readOptional("docs/adr/README.md")
	if err != nil {
		return nil, &RenderError{Code: "core_docs_missing", Message: "read ADR README source: " + err.Error(), Err: err}
	}
	if !ok {
		adrReadmeRaw = fallbackADRReadme
	}
	adrTemplateRaw, ok, err := sources.readOptional("docs/adr/_template.md")
	if err != nil {
		return nil, &RenderError{Code: "core_docs_missing", Message: "read ADR template source: " + err.Error(), Err: err}
	}
	if !ok {
		adrTemplateRaw = fallbackADRTemplate
	}
	model.CodingRules = NormalizeContent(codingRaw)
	model.EngineeringRules = NormalizeContent(engineeringRaw)
	model.ADRRules = NormalizeContent(adrRuleRaw)
	model.ADRReadme = NormalizeContent(adrReadmeRaw)
	model.ADRTemplate = NormalizeContent(adrTemplateRaw)

	activePacks := model.Packs
	paths := ManagedPaths(activePacks)
	contents := make(map[string]string, len(paths))
	for _, pack := range activePacks {
		body, err := rulepack.Render(pack, policies)
		if err != nil {
			return nil, &RenderError{Code: "render_failed", Message: fmt.Sprintf("render rule pack %s: %v", pack, err), Err: err}
		}
		contents[PackPath(pack)] = body
	}
	builtin := map[string]string{
		"docs/spec/project-management.md": "templates/project-management.md.tmpl",
		"README.md":                       "templates/readme.md.tmpl",
		"CLAUDE.md":                       "templates/claude.md.tmpl",
		"GLOSSARY.md":                     "templates/glossary.md.tmpl",
		"docs/spec/README.md":             "templates/spec-readme.md.tmpl",
	}
	archTemp := "templates/architecture.md.tmpl"
	customArch := false
	if input.Preset != nil && input.Preset.DocTemplatePath != "" {
		data, err := os.ReadFile(input.Preset.DocTemplatePath)
		if err != nil {
			return nil, &RenderError{Code: "invalid_doc_template", Message: fmt.Sprintf("read preset doc_template: %v", err), Err: err}
		}
		archTemp = string(data)
		customArch = true
	}

	for _, rel := range paths {
		if _, ok := contents[rel]; ok {
			continue
		}
		switch rel {
		case "AGENTS.md":
			body, err := renderAgentsDocument(sources, activePacks)
			if err != nil {
				return nil, &RenderError{Code: "render_failed", Message: fmt.Sprintf("render AGENTS.md: %v", err), Err: err}
			}
			contents[rel] = body
		case "docs/agents/rules/coding.md":
			contents[rel] = model.CodingRules
		case "docs/agents/rules/engineering.md":
			contents[rel] = model.EngineeringRules
		case "docs/agents/rules/adr.md":
			contents[rel] = model.ADRRules
		case "docs/adr/README.md":
			contents[rel] = model.ADRReadme
		case "docs/adr/_template.md":
			contents[rel] = model.ADRTemplate
		case "docs/spec/architecture.md":
			var body string
			var err error
			if customArch {
				body, err = renderNamedTemplate(archTemp, model)
			} else {
				body, err = renderEmbeddedTemplate(archTemp, model)
			}
			if err != nil {
				code := "render_failed"
				if customArch {
					code = "invalid_doc_template"
				}
				return nil, &RenderError{Code: code, Message: fmt.Sprintf("render architecture doc: %v", err), Err: err}
			}
			contents[rel] = body
		default:
			tmplName := builtin[rel]
			body, err := renderEmbeddedTemplate(tmplName, model)
			if err != nil {
				return nil, &RenderError{Code: "render_failed", Message: fmt.Sprintf("render %s: %v", rel, err), Err: err}
			}
			contents[rel] = body
		}
	}

	files := make([]RenderedFile, 0, len(paths))
	for _, rel := range paths {
		files = append(files, RenderedFile{Path: rel, Content: finishDocument(contents[rel])})
	}
	return files, nil
}

type layoutSources struct {
	root        string
	builtinRoot string
	builtinSrc  *layout.Source
	builtinDone bool
}

func (s *layoutSources) cleanup() {
	if s.builtinSrc != nil {
		_ = s.builtinSrc.Cleanup()
	}
}

func (s *layoutSources) read(rel string) (string, error) {
	value, ok, err := s.readOptional(rel)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("layout source %s not found", rel)
	}
	return value, nil
}

func (s *layoutSources) readOptional(rel string) (string, bool, error) {
	if s.root != "" {
		data, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(rel)))
		if err == nil {
			return string(data), true, nil
		}
		if !os.IsNotExist(err) {
			return "", false, err
		}
	}
	if !s.builtinDone {
		s.builtinDone = true
		src, err := layout.ResolveBuiltin()
		if err != nil {
			return "", false, err
		}
		s.builtinSrc = src
		s.builtinRoot = src.Root()
	}
	if s.builtinRoot == "" {
		return "", false, nil
	}
	data, err := os.ReadFile(filepath.Join(s.builtinRoot, filepath.FromSlash(rel)))
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	return string(data), true, nil
}

const (
	rulePackIndexMarker  = "<!-- kratos-kit:rule-packs-index -->"
	rulePackRoutesMarker = "<!-- kratos-kit:rule-pack-routes -->"
)

// renderAgentsDocument renders the core AGENTS.md routing source and replaces
// its rule pack insertion markers with only the active capability packs. A
// layout source without markers (older external layouts) falls back to the
// embedded core routing template.
func renderAgentsDocument(sources *layoutSources, packs []string) (string, error) {
	source, ok, err := sources.readOptional("AGENTS.md")
	if err != nil {
		return "", err
	}
	if !ok || !strings.Contains(source, rulePackIndexMarker) || !strings.Contains(source, rulePackRoutesMarker) {
		data, err := fs.ReadFile(templateFS, "templates/agents.md.tmpl")
		if err != nil {
			return "", err
		}
		source = string(data)
	}
	if !strings.Contains(source, rulePackIndexMarker) || !strings.Contains(source, rulePackRoutesMarker) {
		return "", fmt.Errorf("AGENTS.md source is missing rule pack insertion markers")
	}
	indexLines := make([]string, 0, len(packs))
	routeLines := make([]string, 0, len(packs))
	for _, pack := range packs {
		meta, ok := rulepack.Meta(pack)
		if !ok {
			return "", fmt.Errorf("unknown capability rule pack %q", pack)
		}
		indexLines = append(indexLines, fmt.Sprintf("- %s：@docs/agents/rules/packs/%s.md", meta.Task, pack))
		routeLines = append(routeLines, fmt.Sprintf("| %s | `%s` |", meta.Task, pack))
	}
	source = strings.ReplaceAll(source, "\r\n", "\n")
	source = strings.ReplaceAll(source, "\r", "\n")
	lines := strings.Split(source, "\n")
	out := make([]string, 0, len(lines)+len(indexLines)+len(routeLines))
	for _, line := range lines {
		switch strings.TrimSpace(line) {
		case rulePackIndexMarker:
			out = append(out, indexLines...)
		case rulePackRoutesMarker:
			out = append(out, routeLines...)
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n"), nil
}

func renderEmbeddedTemplate(name string, model TemplateModel) (string, error) {
	data, err := fs.ReadFile(templateFS, name)
	if err != nil {
		return "", err
	}
	return renderNamedTemplate(string(data), model)
}

func renderNamedTemplate(source string, model TemplateModel) (string, error) {
	funcs := template.FuncMap{
		"join": func(values []string, sep string) string {
			return strings.Join(values, sep)
		},
		"codeList": codeList,
		"cell": func(value string) string {
			value = strings.ReplaceAll(value, "\r\n", " ")
			value = strings.ReplaceAll(value, "\n", " ")
			value = strings.ReplaceAll(value, "|", `\|`)
			return value
		},
		"default": func(fallback, value string) string {
			if value == "" {
				return fallback
			}
			return value
		},
	}
	tmpl, err := template.New("doc").Funcs(funcs).Option("missingkey=error").Parse(source)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, model); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func finishDocument(body string) []byte {
	body = NormalizeContent(body)
	if strings.HasPrefix(body, OwnershipHeader+"\n") {
		return []byte(body)
	}
	return []byte(OwnershipHeader + "\n\n" + body)
}

func codeList(values []string) string {
	if len(values) == 0 {
		return "无"
	}
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, "`"+value+"`")
	}
	return strings.Join(parts, ", ")
}

func sortPacks(packs []string) []string {
	out := rulepack.Sort(packs)
	if out == nil {
		return []string{}
	}
	return out
}

func sortedStrings(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	if out == nil {
		return []string{}
	}
	return out
}

func orderMetadataApps(apps []meta.App) []meta.App {
	rank := func(layer string) int {
		switch layer {
		case "service":
			return 0
		case "admin":
			return 1
		case "interface":
			return 2
		default:
			return 3
		}
	}
	out := slices.Clone(apps)
	slices.SortStableFunc(out, func(a, b meta.App) int {
		if ra, rb := rank(a.Layer), rank(b.Layer); ra != rb {
			return ra - rb
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

func sortedComponentNames(app meta.App) []string {
	out := make([]string, 0, len(app.Components))
	for _, comp := range app.Components {
		out = append(out, comp.Name)
	}
	slices.Sort(out)
	return out
}

func transportForLayer(layer string) string {
	if layer == "interface" {
		return "HTTP"
	}
	return "gRPC"
}

func appConfigSections(app meta.App, rel RelationApp, hasRel bool, manifestFor func(string) (component.Manifest, bool)) []string {
	seen := map[string]bool{}
	add := func(section string) {
		if section != "" {
			seen[section] = true
		}
	}
	if app.Layer == "interface" {
		add("server.http")
	} else {
		add("server.grpc")
	}
	components := sortedComponentNames(app)
	for _, name := range components {
		manifest, ok := manifestFor(name)
		if !ok {
			continue
		}
		for _, field := range manifest.ProtoFields {
			switch field.Message {
			case "Data":
				add("data." + field.Name)
			case "Bootstrap":
				add(field.Name)
			}
		}
		if name == "grpc-client" && hasRel && rel.DependsOnDeclared {
			for _, dep := range rel.DependsOn {
				add("clients." + dep)
			}
		}
	}
	out := make([]string, 0, len(seen))
	for section := range seen {
		out = append(out, section)
	}
	slices.Sort(out)
	return out
}

func appDataSubjects(appName string, rel RelationApp, hasRel bool, relations Relations) []string {
	seen := map[string]bool{}
	topSubjects := map[string]bool{}
	for _, entry := range relations.DataOwnership {
		topSubjects[entry.Subject] = true
		if entry.Owner == appName {
			seen[entry.Subject] = true
		}
	}
	if hasRel {
		for _, subject := range rel.DataOwnership {
			if !topSubjects[subject] {
				seen[subject] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for subject := range seen {
		out = append(out, subject)
	}
	slices.Sort(out)
	return out
}

func templateDataOwnership(relations Relations, apps []meta.App) []TemplateDataOwnership {
	topSubjects := map[string]bool{}
	out := make([]TemplateDataOwnership, 0, len(relations.DataOwnership))
	for _, entry := range relations.DataOwnership {
		topSubjects[entry.Subject] = true
		desc := entry.Description
		if strings.TrimSpace(desc) == "" {
			desc = todoResponsibility
		}
		out = append(out, TemplateDataOwnership{Subject: entry.Subject, Owner: entry.Owner, Description: desc})
	}
	relApps := make(map[string]RelationApp, len(relations.Apps))
	for _, app := range relations.Apps {
		relApps[app.Name] = app
	}
	for _, app := range apps {
		rel, ok := relApps[app.Name]
		if !ok {
			continue
		}
		for _, subject := range rel.DataOwnership {
			if topSubjects[subject] {
				continue
			}
			topSubjects[subject] = true
			out = append(out, TemplateDataOwnership{Subject: subject, Owner: app.Name, Description: todoResponsibility})
		}
	}
	slices.SortStableFunc(out, func(a, b TemplateDataOwnership) int {
		if c := strings.Compare(a.Subject, b.Subject); c != 0 {
			return c
		}
		return strings.Compare(a.Owner, b.Owner)
	})
	return out
}

func componentSummary(apps []meta.App, manifestFor func(string) (component.Manifest, bool)) []TemplateComponent {
	appsByComponent := map[string]map[string]bool{}
	for _, app := range apps {
		for _, comp := range app.Components {
			if appsByComponent[comp.Name] == nil {
				appsByComponent[comp.Name] = map[string]bool{}
			}
			appsByComponent[comp.Name][app.Name] = true
		}
	}
	names := make([]string, 0, len(appsByComponent))
	for name := range appsByComponent {
		names = append(names, name)
	}
	slices.Sort(names)
	out := make([]TemplateComponent, 0, len(names))
	for _, name := range names {
		item := TemplateComponent{Name: name}
		if manifest, ok := manifestFor(name); ok {
			item.Category = manifest.Category
			item.Description = manifest.Description
		}
		for appName := range appsByComponent[name] {
			item.Apps = append(item.Apps, appName)
		}
		slices.Sort(item.Apps)
		out = append(out, item)
	}
	return out
}

func effectivePolicies(input Input) map[string]any {
	policies := map[string]any{}
	if input.Preset != nil {
		maps.Copy(policies, input.Preset.Policies)
	}
	maps.Copy(policies, input.Relations.Policies)
	return policies
}

func templatePolicies(policies map[string]any) []TemplatePolicy {
	if len(policies) == 0 {
		return []TemplatePolicy{}
	}
	keys := make([]string, 0, len(policies))
	for key := range policies {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	out := make([]TemplatePolicy, 0, len(keys))
	for _, key := range keys {
		out = append(out, TemplatePolicy{Key: key, Value: formatPolicyValue(policies[key])})
	}
	return out
}

func formatPolicyValue(value any) string {
	switch typed := value.(type) {
	case string:
		return strconv.Quote(typed)
	default:
		return fmt.Sprintf("%v", typed)
	}
}

func adrText(refs []string, adrs adrIndex) string {
	if len(refs) == 0 {
		return todoADR
	}
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		file, id, title, status, ok := adrs.resolve(ref)
		if !ok {
			parts = append(parts, todoADR)
			continue
		}
		if id == "" {
			id = ref
		}
		label := "ADR " + id
		if title != "" {
			label += " " + title
		}
		if status != "" {
			label += " (" + status + ")"
		}
		parts = append(parts, fmt.Sprintf("[%s](../adr/%s)", label, file))
	}
	return strings.Join(parts, ", ")
}

func buildADRReferences(refSet map[string]bool, adrs adrIndex) []TemplateADR {
	refs := make([]string, 0, len(refSet))
	for ref := range refSet {
		refs = append(refs, ref)
	}
	slices.Sort(refs)
	out := make([]TemplateADR, 0, len(refs))
	for _, ref := range refs {
		file, id, title, status, ok := adrs.resolve(ref)
		if !ok {
			continue
		}
		if id == "" {
			id = ref
		}
		out = append(out, TemplateADR{
			ID:     id,
			Title:  title,
			Status: status,
			File:   file,
			Link:   "../adr/" + file,
		})
	}
	return out
}

func buildTopology(model TemplateModel, relApps map[string]RelationApp) []string {
	var lines []string
	for _, frontend := range model.Frontends {
		switch {
		case strings.HasPrefix(frontend.DependsOnText, "TODO:"):
			lines = append(lines, fmt.Sprintf("- 前端 `%s`：%s", frontend.Name, frontend.DependsOnText))
		case len(frontend.DependsOn) == 0:
			lines = append(lines, fmt.Sprintf("- 前端 `%s`：无依赖", frontend.Name))
		default:
			for _, dep := range frontend.DependsOn {
				lines = append(lines, fmt.Sprintf("- 前端 `%s` → 接口 `%s`", frontend.Name, dep))
			}
		}
	}
	for _, app := range model.Applications {
		rel, hasRel := relApps[app.Name]
		if !hasRel || !rel.DependsOnDeclared {
			lines = append(lines, fmt.Sprintf("- 应用 `%s`：%s", app.Name, todoRelations))
		} else if len(app.DependsOn) == 0 {
			lines = append(lines, fmt.Sprintf("- 应用 `%s`：无跨应用调用", app.Name))
		} else {
			for _, dep := range app.DependsOn {
				lines = append(lines, fmt.Sprintf("- 应用 `%s` → 应用 `%s`", app.Name, dep))
			}
		}
		if hasRel {
			for _, external := range sortedStrings(rel.ExternalDeps) {
				lines = append(lines, fmt.Sprintf("- 应用 `%s` → 外部系统 `%s`", app.Name, external))
			}
		}
		for _, comp := range app.Components {
			lines = append(lines, fmt.Sprintf("- 应用 `%s` → 组件 `%s`", app.Name, comp))
		}
	}
	return lines
}

type adrIndex struct {
	dir     string
	entries []string
	meta    map[string]adrMeta
}

type adrMeta struct {
	id     string
	title  string
	status string
}

func loadADRIndex(dir string) adrIndex {
	idx := adrIndex{dir: dir, meta: map[string]adrMeta{}}
	if dir == "" {
		return idx
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return idx
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		idx.entries = append(idx.entries, entry.Name())
	}
	slices.Sort(idx.entries)
	return idx
}

func (idx adrIndex) resolve(ref string) (file, id, title, status string, ok bool) {
	for _, name := range idx.entries {
		stem := strings.TrimSuffix(name, ".md")
		if stem != ref && !strings.HasPrefix(stem, ref+"-") && !strings.HasPrefix(stem, ref+"_") {
			continue
		}
		meta := idx.frontmatter(name)
		return name, meta.id, meta.title, meta.status, true
	}
	return "", "", "", "", false
}

func (idx adrIndex) frontmatter(name string) adrMeta {
	if cached, ok := idx.meta[name]; ok {
		return cached
	}
	meta := adrMeta{}
	record, has, errs, err := adr.ParseFile(filepath.Join(idx.dir, name))
	if err == nil && has && len(errs) == 0 {
		meta.id = record.ID
		meta.title = record.Title
		meta.status = record.Status
	}
	idx.meta[name] = meta
	return meta
}
