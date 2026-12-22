package data

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/dxinli/kratos-kit/internal/meta"
	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/proto"
	"github.com/dxinli/kratos-kit/internal/render"
	"github.com/dxinli/kratos-kit/internal/rewrite"
)

// addDownstream plans one downstream service: scan its proto for typed
// endpoints, render the adapter and the seams, and record the changes.
func (r *genRun) addDownstream(entry dataDownstreamEntry, target string) error {
	appDir := filepath.Join("app", r.opts.App.Layer, r.opts.App.Name)

	protoDir := filepath.Join("api", entry.DownstreamApp, "v1")
	service, err := proto.ScanService(protoDir, entry.Service)
	if err != nil {
		return err
	}
	methods := service.Methods

	// conf_grpc_client.proto: the typed Clients message + field.
	confPath := filepath.Join(appDir, "internal", "conf", "conf_grpc_client.proto")
	conf, err := r.readTarget(confPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", confPath, err)
	}
	// The Clients message stays keyed by downstream application: its endpoint
	// is per downstream, whichever RPC services the adapter generates.
	fieldName := naming.SnakeName(entry.DownstreamApp)
	msgName := naming.PascalName(entry.DownstreamApp)
	confContent, err := appendClientsMessage(string(conf), msgName, fieldName, entry)
	if err != nil {
		return err
	}
	if confContent != string(conf) {
		r.changes = append(r.changes, rewrite.Change{Path: confPath, Content: confContent, Create: !rewrite.FileExists(r.root, confPath), Kind: "clients-fields"})
	}

	// config.yaml: the endpoint under the clients root key.
	configPath := filepath.Join(appDir, "configs", "config.yaml")
	config, err := r.readTarget(configPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", configPath, err)
	}
	configContent, err := appendClientsConfig(string(config), entry, service, fieldName)
	if err != nil {
		return err
	}
	if configContent != string(config) {
		r.changes = append(r.changes, rewrite.Change{Path: configPath, Content: configContent, Create: !rewrite.FileExists(r.root, configPath), Kind: "config-clients"})
	}

	// data/<service>.go: the adapter file, created once per RPC service.
	dataPath := filepath.Join(appDir, "internal", "data", target+".go")
	if _, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(dataPath))); err == nil {
		return nil
	}
	adapter, err := renderDownstreamAdapter(service, methods, entry, r.opts.App, r.module, target)
	if err != nil {
		return err
	}
	r.changes = append(r.changes, rewrite.Change{Path: dataPath, Content: adapter, Create: true, Kind: "adapter"})

	// biz/repo.go: view struct + Repo interface, appended only.
	bizPath := filepath.Join(appDir, "internal", "biz", "repo.go")
	biz, err := r.readTarget(bizPath)
	if err != nil {
		if os.IsNotExist(err) {
			biz = []byte("package biz\n\nimport \"context\"\n")
		} else {
			return fmt.Errorf("read %s: %w", bizPath, err)
		}
	}
	bizContent, err := appendDownstreamRepo(string(biz), service, methods, entry)
	if err != nil {
		return err
	}
	if bizContent != string(biz) {
		r.changes = append(r.changes, rewrite.Change{Path: bizPath, Content: bizContent, Create: !rewrite.FileExists(r.root, bizPath), Kind: "repo"})
	}

	// data.go: adapter field, construction, close, providers.
	dataGoPath := filepath.Join(appDir, "internal", "data", "data.go")
	dataGo, err := r.readTarget(dataGoPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", dataGoPath, err)
	}
	dataGoContent, err := appendDataGo(string(dataGo), target, entry)
	if err != nil {
		return err
	}
	if dataGoContent != string(dataGo) {
		r.changes = append(r.changes, rewrite.Change{Path: dataGoPath, Content: dataGoContent, Create: !rewrite.FileExists(r.root, dataGoPath), Kind: "data assembly"})
	}
	return nil
}

// readTarget returns a target's current bytes, preferring content this run
// already planned for it: several --downstream entries compose into one file,
// and the plan is applied only after every entry is planned.
func (r *genRun) readTarget(path string) ([]byte, error) {
	path = filepath.ToSlash(path)
	for _, change := range r.changes {
		if filepath.ToSlash(change.Path) == path {
			return []byte(change.Content), nil
		}
	}
	return os.ReadFile(filepath.Join(r.root, filepath.FromSlash(path)))
}

// appendClientsMessage appends the typed downstream message and its field to
// the Clients message at the clients-fields marker; the field number is the
// current maximum + 1 so repeated runs never collide. The Clients field is
// keyed by downstream application (fulfillment); adapters, not config, are
// named after the RPC service.
func appendClientsMessage(content, msgName, fieldName string, entry dataDownstreamEntry) (string, error) {
	lines := strings.Split(content, "\n")
	index := indexOfMarkerLine(lines, "clients-fields")
	if index < 0 {
		return "", fmt.Errorf("clients-fields marker is absent from conf_grpc_client.proto; install the grpc-client component first (kratos-kit app component add <app> grpc-client)")
	}
	if strings.Contains(content, "message "+msgName+" {") {
		return content, nil
	}

	fieldNumber := nextClientsFieldNumber(lines, index)
	field := fmt.Sprintf("  %s %s = %d [(buf.validate.field).required = true];", msgName, fieldName, fieldNumber)
	newMessage := fmt.Sprintf("message %s {\n  // 由 %s.%s 的 rpc 声明生成；endpoint 由 config.yaml 的 clients.%s.endpoint 提供。\n  string endpoint = 1 [(buf.validate.field).string.min_len = 1];\n}", msgName, entry.DownstreamApp, entry.Service, fieldName)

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
	fields := strings.Fields(line)
	if len(fields) < 4 || fields[2] != "=" {
		return 0, false
	}
	return leadingDecimal(fields[3])
}

// leadingDecimal parses the leading signed decimal digits of s, so trailing
// proto syntax such as ";" after a field number is tolerated.
func leadingDecimal(s string) (int, bool) {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == digits {
		return 0, false
	}
	n, err := strconv.Atoi(s[:i])
	return n, err == nil
}

// appendClientsConfig appends the endpoint of one downstream service under the
// clients root key, once per service. The marker is resolved inside the
// clients root specifically: an interface app may also carry a data root with
// the same marker (redis), so a bare first-marker lookup would insert the
// endpoint under data.
func appendClientsConfig(content string, entry dataDownstreamEntry, service proto.DownstreamService, name string) (string, error) {
	if strings.Contains(content, name+":") {
		return content, nil
	}
	lines := strings.Split(content, "\n")
	index := configDataMarkerForRoot(lines, "clients")
	if index < 0 {
		if hasTopLevelYAMLKey(lines, "clients") {
			return "", fmt.Errorf("clients root key exists in configs/config.yaml but the kratos-kit:config-data marker does not; hand-edited config is not rewritten")
		}
		return "", fmt.Errorf("clients root key is absent from configs/config.yaml; install the grpc-client component first (kratos-kit app component add <app> grpc-client)")
	}
	if root := configRootIndex(lines, "clients"); root >= 0 && root == index {
		// The grpc-client shell writes the root body-less (`clients: {}`):
		// expand it to a block before the first endpoint sits inside it.
		lines = expandConfigRoot(lines, root, "clients", "kratos-kit:config-data")
		index++
	}
	out := make([]string, 0, len(lines)+2)
	out = append(out, lines[:index+1]...)
	out = append(out, "  "+name+":", "    endpoint: \"${CLIENTS_"+naming.EnvPrefixFromName(entry.DownstreamApp)+"_ENDPOINT:"+defaultEndpoint(service)+"}\"")
	out = append(out, lines[index+1:]...)
	return strings.Join(out, "\n"), nil
}

// configDataMarkerForRoot finds the kratos-kit:config-data marker inside the
// block of one top-level YAML root key, or -1.
func configDataMarkerForRoot(lines []string, rootKey string) int {
	root := configRootIndex(lines, rootKey)
	if root < 0 {
		return -1
	}
	if strings.Contains(lines[root], "kratos-kit:config-data") {
		return root
	}
	for i := root + 1; i < len(lines); i++ {
		if isTopLevelYAMLLine(lines[i]) {
			break
		}
		if strings.Contains(lines[i], "kratos-kit:config-data") {
			return i
		}
	}
	return -1
}

// configRootIndex finds the line declaring one top-level YAML root key, in
// block form (`clients:`) or inline empty-mapping form (`clients: {}`), or -1.
func configRootIndex(lines []string, rootKey string) int {
	prefix := rootKey + ":"
	for i, line := range lines {
		if !isTopLevelYAMLLine(line) {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == prefix || strings.HasPrefix(trimmed, prefix+" ") {
			return i
		}
	}
	return -1
}

// expandConfigRoot rewrites an inline empty root (`clients: {}  # marker`) as a
// block root (`clients:` + indented marker) so entries can be inserted inside
// it, returning the new lines.
func expandConfigRoot(lines []string, root int, rootKey, marker string) []string {
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:root]...)
	out = append(out, rootKey+":", "  # "+marker)
	out = append(out, lines[root+1:]...)
	return out
}

// hasTopLevelYAMLKey reports whether one top-level key exists.
func hasTopLevelYAMLKey(lines []string, key string) bool {
	return configRootIndex(lines, key) >= 0
}

// isTopLevelYAMLLine reports whether a line starts a top-level YAML key
// (column zero, not a comment or a blank line).
func isTopLevelYAMLLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return false
	}
	return line == strings.TrimLeft(line, " \t")
}

// defaultEndpoint derives the default endpoint from the downstream proto: the
// HTTP rule when the service writes one, otherwise the gRPC convention.
func defaultEndpoint(service proto.DownstreamService) string {
	if service.HTTPRule != "" {
		return "127.0.0.1:8080"
	}
	return "127.0.0.1:9000"
}

// appendRepo appends the view struct and the downstream Repo interface to
// biz/repo.go, without overwriting existing declarations.
func appendDownstreamRepo(content string, service proto.DownstreamService, methods []proto.DownstreamMethod, entry dataDownstreamEntry) (string, error) {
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
	var b strings.Builder
	b.Grow(len(content) + 256)
	b.WriteString(content)
	if !strings.HasSuffix(content, "\n") {
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	fmt.Fprintf(&b, "// %s 是 %s.%s 的视图：适配器返回的领域结构。\n", structName, entry.DownstreamApp, entry.Service)
	fmt.Fprintf(&b, "type %s struct {\n", structName)
	needsTime := false
	for _, field := range fields {
		goType, _ := downstreamViewType(field.Type, service.Enums)
		if goType == "*time.Time" {
			needsTime = true
		}
		fmt.Fprintf(&b, "\t%s %s\n", naming.GoFieldName(field.Name), goType)
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// %s 实现下游 %s.%s 的读端口；由 data 的适配器实现。\n", repoName, entry.DownstreamApp, entry.Service)
	fmt.Fprintf(&b, "type %s interface {\n", repoName)
	for _, method := range methods {
		fmt.Fprintf(&b, "\t// %s 调用下游 %s。\n", method.BizName, method.RPCName)
		fmt.Fprintf(&b, "\t%s(ctx context.Context, %s) (*%s, error)\n", method.BizName, method.BizArgs, structName)
	}
	b.WriteString("}\n")
	out := b.String()
	if needsTime {
		out = mergeGoImports(out, []string{"time"})
	}
	return out, nil
}

// downstreamViewType maps one proto field type onto the biz view's Go type
// and the conversion the adapter applies to the protobuf getter: scalars map
// directly, google.protobuf.Timestamp becomes *time.Time, enum types become
// string, and other messages fall back to any so the skeleton still compiles
// (the field is typed by hand with the business slice).
func downstreamViewType(protoType string, enums map[string]bool) (goType, conversion string) {
	typ := strings.TrimSpace(protoType)
	typ = strings.TrimPrefix(typ, "optional ")
	switch typ {
	case "string":
		return "string", "direct"
	case "bool":
		return "bool", "direct"
	case "int32", "sint32", "sfixed32":
		return "int32", "direct"
	case "int64", "sint64", "sfixed64":
		return "int64", "direct"
	case "uint32", "fixed32":
		return "uint32", "direct"
	case "uint64", "fixed64":
		return "uint64", "direct"
	case "float":
		return "float32", "direct"
	case "double":
		return "float64", "direct"
	case "bytes":
		return "[]byte", "direct"
	case "google.protobuf.Timestamp", ".google.protobuf.Timestamp":
		return "*time.Time", "time"
	}
	if enums[messageBaseName(typ)] {
		return "string", "enum"
	}
	return "any", "direct"
}

// repoStructFields derives the view struct fields from the service's wrapper
// message: GetStoreResponse{Store store} -> Store's fields, so the view
// carries the downstream entity, not the response shell.
func repoStructFields(service proto.DownstreamService) []proto.Field {
	return service.ViewFields
}

// planAdapterTargets names every downstream adapter after its RPC service:
// StoreService -> store, so the file, type, Data field and constructor are
// store.go / storeRepo / store / newStoreRepo. Two downstream applications
// exposing the same service name, or an existing adapter file that belongs to
// another downstream, upgrade to <downstream>_<service> (fulfillment_store).
func planAdapterTargets(root, appDir string, entries []dataDownstreamEntry) map[string]string {
	dataDir := filepath.Join(root, filepath.FromSlash(filepath.Join(appDir, "internal", "data")))
	counts := map[string]int{}
	for _, entry := range entries {
		counts[adapterBase(entry)]++
	}
	targets := make(map[string]string, len(entries))
	for _, entry := range entries {
		base := adapterBase(entry)
		target := base
		if counts[base] > 1 || adapterFileBelongsToOther(dataDir, base, entry) {
			target = naming.SnakeName(entry.DownstreamApp) + "_" + base
		}
		targets[downstreamKey(entry)] = target
	}
	return targets
}

// adapterBase is the RPC-service-derived adapter name: StoreService -> store.
func adapterBase(entry dataDownstreamEntry) string {
	service := strings.TrimSuffix(entry.Service, "Service")
	if service == "" {
		service = entry.Service
	}
	return snakeCamel(service)
}

// adapterFileBelongsToOther reports whether data/<base>.go already exists and
// was generated for a different downstream service.
func adapterFileBelongsToOther(dataDir, base string, entry dataDownstreamEntry) bool {
	content, err := os.ReadFile(filepath.Join(dataDir, base+".go"))
	if err != nil {
		return false
	}
	return !strings.Contains(string(content), "下游适配器："+downstreamKey(entry)+" ")
}

// downstreamKey is the <app>.<RpcService> identity of one --downstream entry.
func downstreamKey(entry dataDownstreamEntry) string {
	return entry.DownstreamApp + "." + entry.Service
}

// snakeCamel converts a PascalCase proto identifier to snake_case:
// FulfillmentStore -> fulfillment_store, Store -> store.
func snakeCamel(name string) string {
	var b strings.Builder
	b.Grow(len(name) + 4)
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteByte(byte(r - 'A' + 'a'))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// appendDataGo appends the adapter's field, construction, close and ProviderSet
// entry to data.go, at the component's markers. The adapter type is the
// service-named <target>Repo (store -> storeRepo, fulfillment_store ->
// fulfillmentStoreRepo); the Data field keeps the snake target name.
func appendDataGo(content, target string, entry dataDownstreamEntry) (string, error) {
	pascal := pascalTarget(target)
	provider := pascal + "Repo"
	repoType := lowerFirst(provider)
	constructor := "new" + provider
	repoField := target + " *" + repoType
	if strings.Contains(content, repoField) {
		return content, nil
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")

	if index := indexOfMarkerLine(lines, "data-downstreams"); index >= 0 {
		lines = insertAfterLines(lines, index, "\t"+repoField)
	} else {
		return "", fmt.Errorf("kratos-kit:data-downstreams marker is absent from data.go; the grpc-client component must be installed first")
	}

	init := "\t" + fmt.Sprintf("%s, err := %s(clientsCfg.%s)\n\tif err != nil {\n\t\treturn nil, nil, err\n\t}\n\td.%s = %s", target, constructor, naming.PascalName(entry.DownstreamApp), target, target)
	// NewData assigns d before the data-init marker, so the construction
	// blocks follow the marker rather than being dropped into the assignment
	// expression.
	if index := indexOfMarkerLine(lines, "data-init"); index >= 0 {
		lines = insertAfterLines(lines, index, init)
	} else if index := indexOfMarkerLine(lines, "data-params"); index >= 0 {
		// An older skeleton without data-init: append the blocks before the
		// closing parenthesis of the parameter list.
		lines = insertAfterLines(lines, index, init)
	} else {
		return "", fmt.Errorf("kratos-kit:data-init marker is absent from data.go; the grpc-client component must be installed first")
	}

	closeLine := fmt.Sprintf("\tif d.%s != nil {\n\t\t_ = d.%s.close()\n\t}", target, target)
	if index := indexOfMarkerLine(lines, "data-close"); index >= 0 {
		// The data-close marker sits inside the Close body, so the close
		// lines follow it directly.
		lines = insertAfterLines(lines, index, closeLine)
	}

	if index := indexOfMarkerLine(lines, "providers"); index >= 0 {
		entryName := "New" + provider
		if !anyLineContains(lines, entryName+",") {
			lines = insertAfterLines(lines, index, "\t"+entryName+",")
		}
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
	// FieldName is the Data field of this adapter: store, or
	// fulfillment_store on a service-name collision.
	FieldName string
	// ConverterName is the toBiz function name derived from the target:
	// toStore, or toFulfillmentStore on a collision (two adapters must not
	// declare the same converter).
	ConverterName string
	// ClientsField is the Clients config field this adapter reads: the
	// downstream application key (fulfillment), shared by its services.
	ClientsField string
	// ClientsMessage is the generated Clients message type of this adapter:
	// Clients_Store.
	ClientsMessage string
	RepoName       string
	// RepoNameLower is the unexported adapter type name: StoreRepo ->
	// storeRepo.
	RepoNameLower string
	// View is the biz view type name the adapter returns, e.g. Store.
	View    string
	Methods []downstreamAdapterMethod
	// Converter renders the view conversion once; nil when no typed method
	// shares the service view.
	Converter *downstreamAdapterConverter
}

// downstreamAdapterMethod is one rendered Repo method and the field
// conversions of its view converter.
type downstreamAdapterMethod struct {
	RPCName      string
	BizName      string
	BizArgs      string
	Typed        bool
	Request      string
	Setters      string
	WrapperField string
	RespMessage  string
	Fields       []downstreamAdapterField
}

// downstreamAdapterField is one view field's protobuf getter and conversion.
type downstreamAdapterField struct {
	GoName     string
	GetterName string
	// Conversion is "direct", "time" or "enum": assign the getter, convert a
	// timestamp to *time.Time, or convert an enum to string.
	Conversion string
}

// downstreamAdapterConverter renders to<View> once for the typed methods that
// share the service view.
type downstreamAdapterConverter struct {
	RespMessage string
	Fields      []downstreamAdapterField
}

// adapterMethods maps the scanned methods onto the render shapes and picks
// the single converter: a second entity shape falls back to a compilable
// TODO skeleton instead of defining a duplicate converter.
func adapterMethods(service proto.DownstreamService, methods []proto.DownstreamMethod) ([]downstreamAdapterMethod, *downstreamAdapterConverter) {
	out := make([]downstreamAdapterMethod, 0, len(methods))
	var converter *downstreamAdapterConverter
	for _, method := range methods {
		view := downstreamAdapterMethod{
			RPCName:      method.RPCName,
			BizName:      method.BizName,
			BizArgs:      method.BizArgs,
			Typed:        method.Typed,
			Request:      method.Request,
			Setters:      method.Setters,
			WrapperField: method.WrapperField,
			RespMessage:  method.RespMessage,
		}
		if !method.Typed || len(method.WrapperFields) == 0 || !sameMessageName(method.RespMessage, service.ViewMessage) {
			view.Typed = false
			out = append(out, view)
			continue
		}
		if converter == nil {
			converter = &downstreamAdapterConverter{RespMessage: method.RespMessage}
			for _, field := range method.WrapperFields {
				_, conversion := downstreamViewType(field.Type, service.Enums)
				converter.Fields = append(converter.Fields, downstreamAdapterField{
					GoName:     field.GoName,
					GetterName: field.GetterName,
					Conversion: conversion,
				})
			}
		}
		view.Fields = converter.Fields
		out = append(out, view)
	}
	return out, converter
}

// sameMessageName reports whether two proto type references name the same
// message, ignoring the package qualifier (".fulfillment.v1.Store" vs
// "Store").
func sameMessageName(a, b string) bool {
	base := messageBaseName(a)
	return base != "" && base == messageBaseName(b)
}

// messageBaseName strips the leading dot and package qualifier from a proto
// type reference.
func messageBaseName(name string) string {
	name = strings.TrimPrefix(strings.TrimSpace(name), ".")
	if index := strings.LastIndex(name, "."); index >= 0 {
		return name[index+1:]
	}
	return name
}

//go:embed internal/templates/downstream_adapter.go.tmpl
var downstreamAdapterTemplate string

// renderDownstreamAdapter renders data/<downstream>.go: the typed client,
// connection, Repo methods and the toBiz conversions.
func renderDownstreamAdapter(service proto.DownstreamService, methods []proto.DownstreamMethod, entry dataDownstreamEntry, app meta.App, module, target string) (string, error) {
	methodViews, converter := adapterMethods(service, methods)
	pascal := pascalTarget(target)
	data := downstreamAdapterData{
		Module:         module,
		AppName:        app.Name,
		Layer:          app.Layer,
		Downstream:     entry.DownstreamApp,
		ServiceName:    entry.Service,
		FieldName:      target,
		ConverterName:  "to" + pascal,
		ClientsField:   naming.SnakeName(entry.DownstreamApp),
		ClientsMessage: "Clients_" + naming.PascalName(entry.DownstreamApp),
		RepoName:       pascal + "Repo",
		RepoNameLower:  lowerFirst(pascal) + "Repo",
		View:           service.ViewName,
		Methods:        methodViews,
		Converter:      converter,
	}
	out, err := render.Text("downstream_adapter.go.tmpl", downstreamAdapterTemplate, data)
	if err != nil {
		return "", err
	}
	return render.GoSource("downstream_adapter.go.tmpl", out)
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

// insertAfterLines inserts lines right after the anchor index in place.
func insertAfterLines(lines []string, anchor int, newLines ...string) []string {
	return slices.Insert(lines, anchor+1, newLines...)
}

// anyLineContains reports whether any line holds substr.
func anyLineContains(lines []string, substr string) bool {
	for _, line := range lines {
		if strings.Contains(line, substr) {
			return true
		}
	}
	return false
}

// pascalTarget derives the PascalCase adapter identifier of one snake target:
// store -> Store, fulfillment_store -> FulfillmentStore.
func pascalTarget(target string) string {
	return naming.PascalName(strings.ReplaceAll(target, "_", "-"))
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
				fmt.Fprintf(&b, "\n\t\"%s\"", p)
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
	var b strings.Builder
	b.Grow(len(existing) + len(paths)*24 + 16)
	b.WriteString("import (\n\t\"")
	b.WriteString(existing)
	b.WriteByte('"')
	for _, p := range paths {
		if p != existing {
			b.WriteString("\n\t\"")
			b.WriteString(p)
			b.WriteByte('"')
		}
	}
	b.WriteString("\n)")
	return b.String()
}

// lowerFirst lower-cases the first byte of a name.
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
