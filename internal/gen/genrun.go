package gen

import (
	_ "embed"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/tool"
)

// change is one planned gen write, in the run's write order.
type genChange struct {
	// Path is project-relative slash path of the file.
	Path string
	// Content is the file's full new content ("" for skipped existing files).
	Content string
	// Create reports whether the file did not exist before this run.
	Create bool
	// Kind classifies the write for the --dry-run report.
	Kind string
}

// genRun carries one gen data downstream run: the resolved app, the planned
// changes and the rollback snapshot taken before anything is written.
type genRun struct {
	root   string
	app    meta.App
	runner tool.ToolRunner
	dryRun bool
	check  bool
	stdout io.Writer

	module   string
	apiPaths []string
	changes  []genChange
}

// addDownstream plans one downstream service: scan its proto for typed
// endpoints, render the adapter and the seams, and record the changes.
func (r *genRun) addDownstream(entry dataDownstreamEntry) error {
	appDir := filepath.Join("app", r.app.Layer, r.app.Name)

	protoDir := filepath.Join("api", entry.DownstreamApp, "v1")
	service, err := scanService(protoDir, entry.Service)
	if err != nil {
		return err
	}
	methods, err := scanMethods(protoDir, entry.Service)
	if err != nil {
		return err
	}

	// conf_grpc_client.proto: the typed Clients message + field.
	confPath := filepath.Join(appDir, "internal", "conf", "conf_grpc_client.proto")
	conf, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(confPath)))
	if err != nil {
		return fmt.Errorf("read %s: %w", confPath, err)
	}
	msgName := naming.PascalName(entry.DownstreamApp)
	confContent, err := appendClientsMessage(string(conf), msgName, entry)
	if err != nil {
		return err
	}
	if confContent != string(conf) {
		r.changes = append(r.changes, genChange{Path: confPath, Content: confContent, Create: !fileExistsProject(r.root, confPath), Kind: "clients-fields"})
	}

	// config.yaml: the endpoint under the clients root key.
	configPath := filepath.Join(appDir, "configs", "config.yaml")
	config, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(configPath)))
	if err != nil {
		return fmt.Errorf("read %s: %w", configPath, err)
	}
	configContent, err := appendClientsConfig(string(config), entry, service)
	if err != nil {
		return err
	}
	if configContent != string(config) {
		r.changes = append(r.changes, genChange{Path: configPath, Content: configContent, Create: !fileExistsProject(r.root, configPath), Kind: "config-clients"})
	}

	// data/<downstream>.go: the adapter file, created once per downstream.
	dataPath := filepath.Join(appDir, "internal", "data", entry.DownstreamApp+".go")
	if _, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(dataPath))); err == nil {
		return nil
	}
	adapter, err := renderDownstreamAdapter(service, methods, entry, r.app, r.module)
	if err != nil {
		return err
	}
	r.changes = append(r.changes, genChange{Path: dataPath, Content: adapter, Create: true, Kind: "adapter"})

	// biz/repo.go: view struct + Repo interface, appended only.
	bizPath := filepath.Join(appDir, "internal", "biz", "repo.go")
	biz, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(bizPath)))
	if err != nil {
		if os.IsNotExist(err) {
			biz = []byte("package biz\n\nimport \"context\"\n")
		} else {
			return fmt.Errorf("read %s: %w", bizPath, err)
		}
	}
	bizContent, err := appendRepo(string(biz), service, methods, entry)
	if err != nil {
		return err
	}
	if bizContent != string(biz) {
		r.changes = append(r.changes, genChange{Path: bizPath, Content: bizContent, Create: !fileExistsProject(r.root, bizPath), Kind: "repo"})
	}

	// data.go: adapter field, construction, close, providers.
	dataGoPath := filepath.Join(appDir, "internal", "data", "data.go")
	dataGo, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(dataGoPath)))
	if err != nil {
		return fmt.Errorf("read %s: %w", dataGoPath, err)
	}
	dataGoContent, err := appendDataGo(string(dataGo), service, entry, r.module)
	if err != nil {
		return err
	}
	if dataGoContent != string(dataGo) {
		r.changes = append(r.changes, genChange{Path: dataGoPath, Content: dataGoContent, Create: !fileExistsProject(r.root, dataGoPath), Kind: "data assembly"})
	}
	return nil
}

// appendClientsMessage appends the typed downstream message and its field to
// the Clients message at the clients-fields marker; the field number is the
// current maximum + 1 so repeated runs never collide.
func appendClientsMessage(content, msgName string, entry dataDownstreamEntry) (string, error) {
	index := indexOfMarkerLine(strings.Split(content, "\n"), "clients-fields")
	if index < 0 {
		return "", fmt.Errorf("clients-fields marker is absent from conf_grpc_client.proto; install the grpc-client component first (kratos-kit app component add <app> grpc-client)")
	}
	if strings.Contains(content, "message "+msgName+" {") {
		return content, nil
	}

	lines := strings.Split(content, "\n")
	fieldNumber := nextClientsFieldNumber(lines, index)
	field := fmt.Sprintf("  %s %s = %d [(buf.validate.field).required = true];", msgName, naming.SnakeName(entry.DownstreamApp), fieldNumber)
	newMessage := fmt.Sprintf("message %s {\n  // 由 %s.%s 的 rpc 声明生成；endpoint 由 config.yaml 的 clients.%s.endpoint 提供。\n  string endpoint = 1 [(buf.validate.field).string.min_len = 1];\n}", msgName, entry.DownstreamApp, entry.Service, naming.SnakeName(entry.DownstreamApp))

	out := make([]string, 0, len(lines)+3)
	out = append(out, lines[:index+1]...)
	out = append(out, field, "", newMessage)
	out = append(out, lines[index+1:]...)
	return strings.Join(out, "\n"), nil
}

// nextClientsFieldNumber returns the next Clients field number: the maximum
// existing field number inside the message + 1.
func nextClientsFieldNumber(lines []string, markerIndex int) int {
	max := 0
	for i := markerIndex + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "}" {
			break
		}
		if n, ok := protoFieldNumber(lines[i]); ok && n > max {
			max = n
		}
	}
	return max + 1
}

// protoFieldNumber extracts the field number of one proto field line.
func protoFieldNumber(line string) (int, bool) {
	var name, typ string
	var num int
	n, err := fmt.Sscanf(strings.TrimSpace(line), "%s %s = %d", &name, &typ, &num)
	return num, n == 3 && err == nil
}

// appendClientsConfig appends the endpoint of one downstream service under the
// clients root key, once per service.
func appendClientsConfig(content string, entry dataDownstreamEntry, service downstreamService) (string, error) {
	name := naming.SnakeName(entry.DownstreamApp)
	if strings.Contains(content, name+":") {
		return content, nil
	}
	lines := strings.Split(content, "\n")
	index := indexOfMarkerLine(lines, "config-data")
	if index < 0 {
		if strings.Contains(content, "clients:") {
			return "", fmt.Errorf("clients root key exists in configs/config.yaml but the kratos-kit:config-data marker does not; hand-edited config is not rewritten")
		}
		return "", fmt.Errorf("clients root key is absent from configs/config.yaml; install the grpc-client component first (kratos-kit app component add <app> grpc-client)")
	}
	out := make([]string, 0, len(lines)+2)
	out = append(out, lines[:index+1]...)
	out = append(out, "  "+name+":", "    endpoint: \"${CLIENTS_"+naming.EnvPrefixFromName(entry.DownstreamApp)+"_ENDPOINT:"+defaultEndpoint(service)+"}\"")
	out = append(out, lines[index+1:]...)
	return strings.Join(out, "\n"), nil
}

// defaultEndpoint derives the default endpoint from the downstream proto: the
// HTTP rule when the service writes one, otherwise the gRPC convention.
func defaultEndpoint(service downstreamService) string {
	if service.HTTPRule != "" {
		return "127.0.0.1:8080"
	}
	return "127.0.0.1:9000"
}

// appendRepo appends the view struct and the downstream Repo interface to
// biz/repo.go, without overwriting existing declarations.
func appendRepo(content string, service downstreamService, methods []downstreamMethod, entry dataDownstreamEntry) (string, error) {
	if !strings.HasPrefix(strings.TrimSpace(content), "package ") {
		return "", fmt.Errorf("biz/repo.go has no package declaration")
	}
	structName := strings.TrimSuffix(entry.Service, "Service")
	if service.ViewName != "" {
		structName = service.ViewName
	}
	repoName := structName + "Repo"

	if strings.Contains(content, "type "+repoName+" interface") || strings.Contains(content, "type "+structName+" struct") {
		return content, nil
	}

	fields := repoStructFields(service)
	out := content
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	out += "\n"
	out += fmt.Sprintf("// %s 是 %s.%s 的视图：适配器返回的领域结构。\n", structName, entry.DownstreamApp, entry.Service)
	out += fmt.Sprintf("type %s struct {\n", structName)
	for _, field := range fields {
		out += fmt.Sprintf("\t%s %s\n", naming.GoFieldName(field.Name), field.Type)
	}
	out += "}\n\n"
	out += fmt.Sprintf("// %s 实现下游 %s.%s 的读端口；由 data 的适配器实现。\n", repoName, entry.DownstreamApp, entry.Service)
	out += fmt.Sprintf("type %s interface {\n", repoName)
	for _, method := range methods {
		out += fmt.Sprintf("\t// %s 调用下游 %s。\n", method.BizName, method.RPCName)
		out += fmt.Sprintf("\t%s(ctx context.Context, %s) (*%s, error)\n", method.BizName, method.BizArgs, structName)
	}
	out += "}\n"
	return out, nil
}

// repoStructFields derives the view struct fields from the service's wrapper
// message: GetStoreResponse{Store store} -> Store's fields, so the view
// carries the downstream entity, not the response shell.
func repoStructFields(service downstreamService) []protoField {
	return service.ViewFields
}

// appendDataGo appends the adapter's field, construction, close and ProviderSet
// entry to data.go, at the component's markers.
func appendDataGo(content string, service downstreamService, entry dataDownstreamEntry, module string) (string, error) {
	repoField := naming.SnakeName(entry.DownstreamApp) + " *" + naming.SnakeName(entry.DownstreamApp) + "Repo"
	if strings.Contains(content, repoField) {
		return content, nil
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")

	if index := indexOfMarkerLine(lines, "data-downstreams"); index >= 0 {
		lines = insertAfterLines(lines, index, "\t"+repoField)
	} else {
		return "", fmt.Errorf("kratos-kit:data-downstreams marker is absent from data.go; the grpc-client component must be installed first")
	}

	init := "\t" + fmt.Sprintf("%s, err := new%sRepo(cfg.%s)\n\tif err != nil {\n\t\treturn nil, nil, err\n\t}\n\td.%s = %s", naming.SnakeName(entry.DownstreamApp), naming.PascalName(entry.DownstreamApp), naming.PascalName(entry.DownstreamApp), naming.SnakeName(entry.DownstreamApp), naming.SnakeName(entry.DownstreamApp))
	if index := indexOfMarkerLine(lines, "data-init"); index >= 0 {
		lines = insertAfterLines(lines, index, init)
	} else {
		return "", fmt.Errorf("kratos-kit:data-init marker is absent from data.go; the grpc-client component must be installed first")
	}

	closeLine := fmt.Sprintf("\tif d.%s != nil {\n\t\t_ = d.%s.close()\n\t}", naming.SnakeName(entry.DownstreamApp), naming.SnakeName(entry.DownstreamApp))
	if index := indexOfMarkerLine(lines, "data-close"); index >= 0 {
		// The marker sits in the doc comment above func (d *Data) Close,
		// so the close lines go inside the function body, below its
		// opening line.
		body := index + 1
		for body < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[body]), "func ") {
			body++
		}
		if body < len(lines) {
			lines = insertAfterLines(lines, body, closeLine)
		}
	}

	if index := indexOfMarkerLine(lines, "providers"); index >= 0 {
		end := declUnitEnd(lines, index+1)
		fragment := fmt.Sprintf("var ProviderSet = wire.NewSet(NewData, New%sRepo)", naming.PascalName(entry.DownstreamApp))
		lines = replaceUnit(lines, index+1, end, fragment)
	}

	out := strings.Join(lines, "\n") + "\n"
	return out, nil
}

// downstreamAdapterData is the template value of one downstream adapter.
type downstreamAdapterData struct {
	Module      string
	AppName     string
	Layer       string
	Downstream  string
	ServiceName string
	RepoName    string
	// RepoNameLower is the unexported adapter type name: FulfillmentRepo
	// -> fulfillmentRepo.
	RepoNameLower string
	// View is the biz view type name the adapter returns, e.g. Store.
	View    string
	Methods []downstreamMethod
}

//go:embed templates/downstream_adapter.go.tmpl
var downstreamAdapterTemplate string

// renderDownstreamAdapter renders data/<downstream>.go: the typed client,
// connection, Repo methods and the toBiz conversions.
func renderDownstreamAdapter(service downstreamService, methods []downstreamMethod, entry dataDownstreamEntry, app meta.App, module string) (string, error) {
	data := downstreamAdapterData{
		Module:        module,
		AppName:       app.Name,
		Layer:         app.Layer,
		Downstream:    entry.DownstreamApp,
		ServiceName:   entry.Service,
		RepoName:      naming.PascalName(entry.DownstreamApp) + "Repo",
		RepoNameLower: strings.ToLower(naming.PascalName(entry.DownstreamApp)[:1]) + naming.PascalName(entry.DownstreamApp)[1:] + "Repo",
		View:          service.ViewName,
		Methods:       methods,
	}
	return renderTemplate("downstream_adapter.go.tmpl", downstreamAdapterTemplate, data)
}

// fileExistsProject reports whether a project-relative slash path exists.
func fileExistsProject(root, path string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
	return err == nil
}

// indexOfMarkerLine finds the line carrying one kratos-kit marker.
func indexOfMarkerLine(lines []string, marker string) int {
	comment := "kratos-kit:" + marker
	for i, line := range lines {
		if strings.Contains(line, comment) {
			return i
		}
	}
	return -1
}

// insertAfterLines inserts lines right after the anchor index.
func insertAfterLines(lines []string, anchor int, newLines ...string) []string {
	out := make([]string, 0, len(lines)+len(newLines))
	out = append(out, lines[:anchor+1]...)
	out = append(out, newLines...)
	out = append(out, lines[anchor+1:]...)
	return out
}

// replaceUnit replaces lines[start:end] with the fragment's lines.
func replaceUnit(lines []string, start, end int, fragment string) []string {
	out := make([]string, 0, len(lines)+strings.Count(fragment, "\n")-1)
	out = append(out, lines[:start]...)
	out = append(out, strings.Split(fragment, "\n")...)
	out = append(out, lines[end:]...)
	return out
}

// declUnitEnd returns the exclusive end index of one declaration's signature,
// by paren matching.
func declUnitEnd(lines []string, start int) int {
	depth := 0
	for i := start; i < len(lines); i++ {
		for _, c := range lines[i] {
			switch c {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
	}
	return start
}

// mergeGoImports adds paths to the Go file's import block, promoting a single
// import line to a block or prepending one when absent.
func mergeGoImports(content string, paths []string) string {
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	var out []string
	block := -1
	wrote := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "import (":
			block = len(out)
			out = append(out, line)
		case block >= 0 && trimmed == ")":
			for _, p := range paths {
				if !containsImport(out, p) {
					out = append(out, "\t\""+p+"\"")
				}
			}
			out = append(out, line)
			wrote = true
			block = -1
		case block >= 0:
			out = append(out, line)
		default:
			out = append(out, line)
		}
	}
	if len(paths) > 0 && !wrote {
		for i, line := range out {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "import "); ok && !strings.HasPrefix(rest, "(") {
				out = append(out[:i], append([]string{lineWithImports(line, paths)}, out[i+1:]...)...)
				break
			}
		}
		if !containsAnyImport(out, paths) {
			var b strings.Builder
			b.WriteString("import (")
			for _, p := range paths {
				b.WriteString("\n\t\"" + p + "\"")
			}
			b.WriteString("\n)")
			out = append([]string{b.String()}, out...)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// containsImport reports whether lines hold path.
func containsImport(lines []string, path string) bool {
	for _, line := range lines {
		if strings.Contains(line, `"`+path+`"`) {
			return true
		}
	}
	return false
}

// containsAnyImport reports whether lines hold any of paths.
func containsAnyImport(lines []string, paths []string) bool {
	for _, path := range paths {
		if containsImport(lines, path) {
			return true
		}
	}
	return false
}

// lineWithImports wraps one single import line with the added paths.
func lineWithImports(line string, paths []string) string {
	existing := strings.Trim(strings.TrimPrefix(strings.TrimSpace(line), "import "), `"`)
	block := "import (\n\t\"" + existing + "\""
	for _, p := range paths {
		if p != existing {
			block += "\n\t\"" + p + "\""
		}
	}
	return block + "\n)"
}

// renderTemplate executes one text/template and gofmts Go output.
func renderTemplate(name, text string, data any) (string, error) {
	funcs := template.FuncMap{
		"lowerFirst": func(s string) string {
			if s == "" {
				return s
			}
			return strings.ToLower(s[:1]) + s[1:]
		},
		"upperFirst": func(s string) string {
			if s == "" {
				return s
			}
			return strings.ToUpper(s[:1]) + s[1:]
		},
	}
	tmpl, err := template.New(name).Funcs(funcs).Option("missingkey=error").Parse(text)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %v", name, err)
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, data); err != nil {
		return "", fmt.Errorf("render template %s: %v", name, err)
	}
	formatted, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("gofmt %s: %v", name, err)
	}
	return string(formatted), nil
}

// sortChanges orders the plan deterministically for reporting and writing.
func sortChanges(changes []genChange) {
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
}
