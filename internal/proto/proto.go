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
		request := messages[rpc.Request]
		args := scanArgs(request)
		method := DownstreamMethod{
			RPCName: rpc.Name,
			BizName: rpc.Name,
			BizArgs: args,
			Request: rpc.Request,
		}
		responder := messages[rpc.Response]
		if request != nil && responder != nil && allStringFields(request) && responderWraps(responder, messages) {
			method.Typed = true
			method.WrapperField = naming.GoGetterName(responder.Fields[0].Name)
			method.RespMessage = trimMessageName(responder.Fields[0].Type)
			wrapper := messages[method.RespMessage]
			if wrapper != nil {
				for _, field := range wrapper.Fields {
					getter := naming.GoGetterName(field.Name)
					method.WrapperFields = append(method.WrapperFields, wrapperField{
						Name:       field.Name,
						Type:       field.Type,
						GoName:     naming.GoFieldName(field.Name),
						GetterName: getter,
						KeyName:    getter[3:],
					})
				}
			}
			method.Setters = settersFrom(request)
		}
		service.Methods = append(service.Methods, method)
	}

	// The view name of the first response message: GetStoreResponse.store
	// leads to a "store" view when it names a declared message, else the
	// service base name. A scalar field type (PingResponse{string msg}) is
	// not a message name and must not become the view name.
	service.ViewName = service.BaseName
	if n := len(service.RespMessages); n > 0 && strings.HasSuffix(service.RespMessages[0].Name, "Response") {
		if wrapper := wrapperMessage(messages, service.RespMessages[0]); wrapper != nil {
			service.ViewName = wrapper.Name
			service.ViewFields = wrapper.Fields
			service.ViewMessage = wrapper.Name
		}
	}
	return service, nil
}

// wrapperMessage resolves the wrapped message field of one response message
// against the scanned messages, or nil when the response carries no single
// declared message field. Scalar and repeated types never resolve.
func wrapperMessage(messages map[string]*message, message message) *message {
	if len(message.Fields) != 1 {
		return nil
	}
	field := message.Fields[0]
	if strings.HasPrefix(field.Type, "repeated") {
		return nil
	}
	return messages[trimMessageName(field.Type)]
}

// trimMessageName reduces a message type reference to its base name.
func trimMessageName(typ string) string {
	if _, base, ok := strings.CutLast(typ, "."); ok {
		return base
	}
	return typ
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
	var b strings.Builder
	for _, field := range request.Fields {
		if field.Type != "string" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(", ")
		}
		b.WriteString(naming.LowerFirst(naming.GoFieldName(field.Name)))
		b.WriteString(" string")
	}
	return b.String()
}

// scanFile walks one proto file and reports messages and rpcs of one named
// service to the visitor: rpcs of other services are skipped.
func scanFile(path, serviceName string, visit func(kind, name string, fields []Field, rpc RPC)) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	content := string(data)
	var (
		inBody   bool
		bodyKind string
		bodyName string
		depth    int
		pending  []Field
		// lastRPC is the name of the file's last rpc declaration, lazily
		// resolved like lastRPCName scans for it, but only once per file.
		lastRPC        string
		lastRPCSet     bool
		resolveLastRPC = func() string {
			if lastRPCSet {
				return lastRPC
			}
			lastRPCSet = true
			for raw := range strings.SplitSeq(content, "\n") {
				line := strings.TrimSpace(raw)
				if strings.HasPrefix(line, "rpc ") {
					if rpc, ok := ParseRPC(line); ok {
						lastRPC = rpc.Name
					}
				}
			}
			return lastRPC
		}
	)
	for raw := range strings.SplitSeq(content, "\n") {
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
			switch bodyKind {
			case "message":
				if name, typ, ok := parseMessageField(line); ok {
					pending = append(pending, Field{Name: name, Type: typ})
				}
			case "service":
				if strings.HasPrefix(line, "option (google.api.http)") {
					if rule, ok := httpRule(line); ok {
						visit("rpc", "", nil, RPC{Name: resolveLastRPC(), HTTPRule: rule})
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
	namePart, body, ok := strings.Cut(rest, "(")
	if !ok {
		return RPC{}, false
	}
	requestPart, after, ok := strings.Cut(body, ")")
	if !ok {
		return RPC{}, false
	}
	_, responsePart, ok := strings.Cut(after, "(")
	if !ok {
		return RPC{}, false
	}
	return RPC{
		Name:     strings.TrimSpace(namePart),
		Request:  strings.TrimSpace(requestPart),
		Response: strings.TrimSuffix(strings.TrimSpace(responsePart), ")"),
	}, true
}

// parseMessageField splits one message body field line into name and type:
// "  string store_id = 1 [ ... ];" -> store_id, string. Repeated fields keep
// their repeated qualifier, oneof members carry no "=" and are skipped.
func parseMessageField(line string) (name, typ string, ok bool) {
	trimmed := strings.TrimSpace(line)
	head, _, found := strings.Cut(trimmed, "=")
	if !found {
		return "", "", false
	}
	fields := strings.Fields(head)
	if len(fields) < 2 {
		return "", "", false
	}
	if len(fields) == 2 {
		return fields[1], fields[0], true
	}
	return fields[len(fields)-1], strings.Join(fields[:len(fields)-1], " "), true
}

// httpRule extracts the HTTP path of one google.api.http option line.
func httpRule(line string) (string, bool) {
	if !strings.Contains(line, `get: "/`) {
		return "", false
	}
	start := strings.Index(line, `"/`)
	if start < 0 {
		return "", false
	}
	rest := line[start+1:]
	rule, _, ok := strings.Cut(rest, `"`)
	if !ok {
		return "", false
	}
	return rule, true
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

// responderWraps reports whether a response message wraps exactly one declared
// message field (e.g. GetStoreResponse{Store store}), so the Repo method can
// convert it through toBiz directly. Scalar and repeated fields never wrap a
// message, whatever their type name happens to be.
func responderWraps(message *message, messages map[string]*message) bool {
	if message == nil || len(message.Fields) != 1 {
		return false
	}
	field := message.Fields[0]
	if strings.HasPrefix(field.Type, "repeated") {
		return false
	}
	return messages[trimMessageName(field.Type)] != nil
}

// settersFrom renders the request literal's assignments from a request
// message's string fields: one per Repo method argument.
func settersFrom(request *message) string {
	if request == nil {
		return ""
	}
	var b strings.Builder
	for _, field := range request.Fields {
		if field.Type != "string" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(", ")
		}
		b.WriteString(naming.GoGetterName(field.Name)[3:])
		b.WriteString(": ")
		b.WriteString(naming.LowerFirst(naming.GoFieldName(field.Name)))
	}
	return b.String()
}

// ScanFileContent walks one proto file's content and reports its messages and
// rpcs of every named service to the visitor.
func ScanFileContent(content string, visit func(kind, name string, fields []Field, rpc RPC)) error {
	var (
		inBody   bool
		bodyKind string
		bodyName string
		depth    int
		pending  []Field
	)
	for raw := range strings.SplitSeq(content, "\n") {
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
