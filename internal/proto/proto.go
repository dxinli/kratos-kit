package proto

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dxinli/kratos-kit/internal/naming"
)

// Field is one field of a scanned proto message, with its Go type.
type Field struct {
	Name string
	Type string
}

// message is one scanned message: its body and its fields.
type message struct {
	Name   string
	Fields []Field
}

// RPC is one rpc declaration of a scanned service: request name,
// response name and the HTTP rule when the proto writes one.
type RPC struct {
	Name     string
	Request  string
	Response string
	HTTPRule string
}

// DownstreamService is the scanned contract of one downstream RPC service:
// its messages and rpc methods.
type DownstreamService struct {
	Name         string
	BaseName     string // Service name minus "Service" suffix
	HTTPRule     string // HTTP rule of the first rpc with one, "" when none
	RespMessages []message
	Methods      []DownstreamMethod
	ViewName     string
	// ViewFields are the view struct's fields, derived from the wrapper
	// message of the first response; empty when the response carries no
	// single message field.
	ViewFields []Field
	// ViewMessage is the message whose fields populate the view; empty when
	// the service has no single-message wrapper to model.
	ViewMessage string
	// Enums holds the enum type names declared in the scanned files, so
	// generators can map an enum field to the domain string type.
	Enums map[string]bool
}

// wrapperField is one toBiz conversion line: the Go view field and its
// protobuf getter.
type wrapperField struct {
	Name string
	// Type is the field's proto type, so the generator can map it onto the
	// biz view's Go type.
	Type       string
	GoName     string
	GetterName string
	// KeyName is the protobuf Go field name for struct literals,
	// e.g. GetStoreId -> StoreId.
	KeyName string
}

// DownstreamMethod is one generated Repo method: the RPC verb mapped to the
// biz call shape, the typed request/response pair and the toBiz conversion.
// Typed methods render full calls; the rest render compilable TODO skeletons.
type DownstreamMethod struct {
	RPCName string
	// BizName is the Repo method name: GetStore for GetStore.
	BizName string
	// BizArgs is the method signature's argument list after ctx.
	BizArgs string
	// Typed reports whether the method renders a full typed call: a request
	// of string fields only and a response wrapping one message field.
	Typed bool
	// Request is the protobuf request message name, e.g. GetStoreRequest.
	Request string
	// Setters is the request literal's field assignments, e.g.
	// "StoreId: storeID".
	Setters string
	// WrapperField is the response message's wrapped message field name,
	// e.g. "store" of GetStoreResponse; "" for direct responses.
	WrapperField string
	// RespMessage is the message the converter takes, e.g. Store.
	RespMessage string
	// WrapperFields are the converter's assignment lines.
	WrapperFields []wrapperField
}

// ScanService scans api/<app>/v1/*.proto for one service declaration:
// its messages, rpc methods and the HTTP rule of the first rpc that writes
// one. An unknown service is an error naming the scanned directory.
func ScanService(dir, serviceName string) (DownstreamService, error) {
	files, err := ProtoFiles(dir)
	if err != nil {
		return DownstreamService{}, err
	}
	if len(files) == 0 {
		return DownstreamService{}, fmt.Errorf("no proto files under %s; the downstream app has no API contract yet", dir)
	}

	var service DownstreamService
	service.Name = serviceName
	service.BaseName = strings.TrimSuffix(serviceName, "Service")

	var rpcs []RPC
	messages := map[string]*message{}
	enums := map[string]bool{}

	for _, file := range files {
		if err := scanFile(file, serviceName, func(kind string, name string, fields []Field, rpc RPC) {
			switch kind {
			case "message":
				if name == serviceName {
					return
				}
				messages[name] = &message{Name: name, Fields: fields}
			case "enum":
				enums[name] = true
			case "rpc":
				rpcs = append(rpcs, rpc)
			}
		}); err != nil {
			return DownstreamService{}, err
		}
	}
	service.Enums = enums
	if len(rpcs) == 0 {
		return DownstreamService{}, fmt.Errorf("service %q not found under %s", serviceName, dir)
	}

	service.RespMessages = make([]message, 0, len(rpcs))
	for _, rpc := range rpcs {
		response, ok := messages[rpc.Response]
		if !ok {
			return DownstreamService{}, fmt.Errorf("rpc %s of service %q references unknown message %q", rpc.Name, serviceName, rpc.Response)
		}
		service.RespMessages = append(service.RespMessages, *response)
		if rpc.HTTPRule != "" && service.HTTPRule == "" {
			service.HTTPRule = rpc.HTTPRule
		}
	}

	service.Methods = make([]DownstreamMethod, 0, len(rpcs))
	for _, rpc := range rpcs {
		args := scanArgs(messages[rpc.Request])
		request := messages[rpc.Request]
		method := DownstreamMethod{
			RPCName: rpc.Name,
			BizName: rpc.Name,
			BizArgs: args,
			Request: rpc.Request,
		}
		responder := messages[rpc.Response]
		if request != nil && responder != nil && allStringFields(request) && responderWraps(responder) {
			method.Typed = true
			method.WrapperField = naming.GoGetterName(responder.Fields[0].Name)
			method.RespMessage = strings.TrimPrefix(responder.Fields[0].Type, ".")
			wrapper := messages[method.RespMessage]
			if wrapper != nil {
				for _, field := range wrapper.Fields {
					method.WrapperFields = append(method.WrapperFields, wrapperField{
						Name:       field.Name,
						Type:       field.Type,
						GoName:     naming.GoFieldName(field.Name),
						GetterName: naming.GoGetterName(field.Name),
						KeyName:    naming.GoGetterName(field.Name)[3:],
					})
				}
			}
			method.Setters = settersFrom(request)
		}
		service.Methods = append(service.Methods, method)
	}

	// The view name of the first response message: GetStoreResponse.store
	// leads to a "store" view when it names a message, else the service
	// base name.
	service.ViewName = service.BaseName
	if n := len(service.RespMessages); n > 0 {
		if view := firstMessageView(service.RespMessages[0]); view != "" {
			service.ViewName = view
			if wrapper := wrapperMessage(messages, service.RespMessages[0]); wrapper != nil {
				service.ViewFields = wrapper.Fields
				service.ViewMessage = wrapper.Name
			}
		}
	}
	return service, nil
}

// wrapperMessage resolves the wrapped message field of one response message
// against the scanned messages, or nil when the response carries no single
// message field.
func wrapperMessage(messages map[string]*message, message message) *message {
	if len(message.Fields) != 1 {
		return nil
	}
	field := message.Fields[0]
	if field.Type == "string" || strings.HasPrefix(field.Type, "repeated") {
		return nil
	}
	name := strings.TrimPrefix(field.Type, ".")
	for _, candidate := range messages {
		if candidate.Name == name {
			return candidate
		}
	}
	return nil
}

// firstMessageView derives the view name from one response message: the
// message's name minus "Response" when it wraps a single message field,
// otherwise "".
func firstMessageView(message message) string {
	if strings.HasSuffix(message.Name, "Response") && len(message.Fields) == 1 {
		field := message.Fields[0]
		if !strings.Contains(field.Type, ".") && !strings.HasPrefix(field.Type, "repeated") {
			return trimMessageName(field.Type)
		}
	}
	return ""
}

// trimMessageName reduces a message type reference to its base name.
func trimMessageName(typ string) string {
	return strings.Split(typ, ".")[len(strings.Split(typ, "."))-1]
}

// ScanMethods derives the generated Repo methods of one service, in proto
// order.
func ScanMethods(dir, serviceName string) ([]DownstreamMethod, error) {
	service, err := ScanService(dir, serviceName)
	if err != nil {
		return nil, err
	}
	return service.Methods, nil
}

// scanArgs derives one Repo method's argument list from the request message:
// one string argument per string field, named by Go field name.
func scanArgs(request *message) string {
	args := []string{}
	for _, field := range request.Fields {
		if field.Type != "string" {
			continue
		}
		goName := naming.GoFieldName(field.Name)
		args = append(args, strings.ToLower(goName[:1])+goName[1:]+" string")
	}
	if len(args) == 0 {
		return ""
	}
	return strings.Join(args, ", ")
}

// scanFile walks one proto file and reports messages and rpcs of one named
// service to the visitor: rpcs of other services are skipped.
func scanFile(path, serviceName string, visit func(kind, name string, fields []Field, rpc RPC)) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	lines := strings.Split(string(data), "\n")

	var (
		inBody   bool
		bodyKind string
		bodyName string
		depth    int
		pending  []Field
	)
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "message "):
			name := strings.TrimSuffix(strings.TrimPrefix(line, "message "), "{")
			inBody, bodyKind, bodyName, depth, pending = true, "message", strings.TrimSpace(name), 1, nil
		case !inBody && strings.HasPrefix(line, "enum "):
			name := strings.TrimSuffix(strings.TrimPrefix(line, "enum "), "{")
			inBody, bodyKind, bodyName, depth, pending = true, "enum", strings.TrimSpace(name), 1, nil
		case strings.HasPrefix(line, "service "):
			name := strings.TrimSuffix(strings.TrimPrefix(line, "service "), "{")
			if strings.TrimSpace(name) != serviceName {
				// Skip another service's body: its rpcs do not belong here.
				inBody, bodyKind = true, "skip"
				continue
			}
			inBody, bodyKind, bodyName, depth = true, "service", strings.TrimSpace(name), 1
		case strings.HasPrefix(line, "rpc ") && bodyKind == "service":
			rpc, ok := ParseRPC(line)
			if ok {
				visit("rpc", "", nil, rpc)
			}
		case inBody && line == "}":
			depth--
			if depth == 0 {
				if bodyKind == "message" {
					visit("message", bodyName, pending, RPC{})
				}
				if bodyKind == "enum" {
					visit("enum", bodyName, nil, RPC{})
				}
				inBody = false
			}
			continue
		case inBody:
			depth += strings.Count(line, "{") + strings.Count(line, "(")
			depth -= strings.Count(line, "}") + strings.Count(line, ")")
			if bodyKind == "message" {
				if name, typ, ok := parseMessageField(line); ok {
					pending = append(pending, Field{Name: name, Type: typ})
				}
			} else if bodyKind == "service" {
				if strings.HasPrefix(line, "option (google.api.http)") {
					if rule, ok := httpRule(line); ok {
						visit("rpc", "", nil, RPC{Name: lastRPCName(lines, line), HTTPRule: rule})
					}
				}
			}
		}
	}
	return nil
}

// ParseRPC splits one rpc declaration line into name, request and response.
func ParseRPC(line string) (RPC, bool) {
	rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "rpc "))
	rest = strings.TrimSuffix(rest, ";")
	rest = strings.TrimSuffix(rest, "{")
	paren := strings.Index(rest, "(")
	if paren < 0 {
		return RPC{}, false
	}
	name := strings.TrimSpace(rest[:paren])
	body := rest[paren+1:]
	reqEnd := strings.Index(body, ")")
	if reqEnd < 0 {
		return RPC{}, false
	}
	request := strings.TrimSpace(body[:reqEnd])
	after := body[reqEnd+1:]
	respStart := strings.Index(after, "(")
	if respStart < 0 {
		return RPC{}, false
	}
	response := strings.TrimSuffix(strings.TrimSpace(after[respStart+1:]), ")")
	return RPC{Name: name, Request: request, Response: response}, true
}

// parseMessageField splits one message body field line into name and type:
// "  string store_id = 1 [ ... ];" -> store_id, string. Repeated fields keep
// their repeated qualifier, oneof members carry no "=" and are skipped.
func parseMessageField(line string) (name, typ string, ok bool) {
	trimmed := strings.TrimSpace(line)
	eq := strings.Index(trimmed, "=")
	if eq < 0 {
		return "", "", false
	}
	head := strings.Fields(trimmed[:eq])
	if len(head) < 2 {
		return "", "", false
	}
	typ = strings.Join(head[:len(head)-1], " ")
	name = head[len(head)-1]
	return name, typ, true
}

// httpRule extracts the HTTP path of one google.api.http option line.
func httpRule(line string) (string, bool) {
	quoted := strings.Contains(line, `get: "/`)
	if !quoted {
		return "", false
	}
	start := strings.Index(line, `"/`)
	end := strings.Index(line[start+1:], `"`)
	if start < 0 || end < 0 {
		return "", false
	}
	return line[start+1 : start+1+end], true
}

// lastRPCName finds the rpc name one option line belongs to, by scanning
// backwards for the rpc declaration.
func lastRPCName(lines []string, option string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "rpc ") {
			rpc, ok := ParseRPC(lines[i])
			if ok {
				return rpc.Name
			}
		}
	}
	return ""
}

// ProtoFiles lists the *.proto files of one directory, sorted by name.
func ProtoFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".proto") {
			continue
		}
		files = append(files, filepath.Join(dir, entry.Name()))
	}
	return files, nil
}

// allStringFields reports whether every field of a message is a string, so a
// typed Repo method can carry every argument without a hand-written conversion.
func allStringFields(message *message) bool {
	if message == nil {
		return false
	}
	for _, field := range message.Fields {
		if field.Type != "string" {
			return false
		}
	}
	return true
}

// responderWraps reports whether a response message wraps exactly one message
// field (e.g. GetStoreResponse{Store store}), so the Repo method can convert
// it through toBiz directly.
func responderWraps(message *message) bool {
	if message == nil || len(message.Fields) != 1 {
		return false
	}
	field := message.Fields[0]
	return field.Type != "string" && !strings.HasPrefix(field.Type, "repeated")
}

// settersFrom renders the request literal's assignments from a request
// message's string fields: one per Repo method argument.
func settersFrom(request *message) string {
	if request == nil {
		return ""
	}
	setters := []string{}
	for _, field := range request.Fields {
		if field.Type != "string" {
			continue
		}
		argName := strings.ToLower(naming.GoFieldName(field.Name)[:1]) + naming.GoFieldName(field.Name)[1:]
		setters = append(setters, naming.GoGetterName(field.Name)[3:]+": "+argName)
	}
	return strings.Join(setters, ", ")
}

// ScanFileContent walks one proto file's content and reports its messages and
// rpcs of every named service to the visitor.
func ScanFileContent(content string, visit func(kind, name string, fields []Field, rpc RPC)) error {
	lines := strings.Split(content, "\n")
	var (
		inBody   bool
		bodyKind string
		bodyName string
		depth    int
		pending  []Field
	)
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "message "):
			name := strings.TrimSuffix(strings.TrimPrefix(line, "message "), "{")
			inBody, bodyKind, bodyName, depth, pending = true, "message", strings.TrimSpace(name), 1, nil
		case strings.HasPrefix(line, "service "):
			name := strings.TrimSuffix(strings.TrimPrefix(line, "service "), "{")
			inBody, bodyKind, bodyName, depth = true, "service", strings.TrimSpace(name), 1
		case strings.HasPrefix(line, "rpc ") && bodyKind == "service":
			if rpc, ok := ParseRPC(line); ok {
				visit("rpc", "", nil, rpc)
			}
		case inBody && line == "}":
			depth--
			if depth == 0 {
				if bodyKind == "message" {
					visit("message", bodyName, pending, RPC{})
				}
				inBody = false
			}
		case inBody:
			depth += strings.Count(line, "{") + strings.Count(line, "(")
			depth -= strings.Count(line, "}") + strings.Count(line, ")")
			if bodyKind == "message" {
				if name, typ, ok := parseMessageField(line); ok {
					pending = append(pending, Field{Name: name, Type: typ})
				}
			}
		}
	}
	return nil
}
