package api

import (
	"fmt"
	"sort"
	"strings"

	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/proto"
	bizrepo "github.com/dxinli/kratos-kit/internal/repo"
)

// renderBizUsecaseHeader renders the header of one annotated service's biz
// usecase file: package, imports, struct and constructor.
func renderBizUsecaseHeader(s apiServicePlan, repo bizrepo.Interface) string {
	var b strings.Builder
	b.WriteString("// Package biz 是用例与纯逻辑层：注解驱动的 service → usecase → Repo 调用链。\n")
	b.WriteString("package biz\n\n")
	b.WriteString("import (\n\t\"context\"\n)\n\n")
	fmt.Fprintf(&b, "// %sUsecase 是 %s 的用例：service 层按注解调用，链路到 %s 为止。\n", s.Base, s.Base, repo.Name)
	fmt.Fprintf(&b, "type %sUsecase struct {\n", s.Base)
	fmt.Fprintf(&b, "\trepo %s\n", repo.Name)
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// New%sUsecase 装配用例。\n", s.Base)
	fmt.Fprintf(&b, "func New%sUsecase(repo %s) *%sUsecase {\n", s.Base, repo.Name, s.Base)
	fmt.Fprintf(&b, "\treturn &%sUsecase{repo: repo}\n", s.Base)
	b.WriteString("}\n\n")
	return b.String()
}

// renderBizUsecaseMethods renders the usecase method blocks of one annotated
// service: one method per annotated RPC calling its Repo method.
func renderBizUsecaseMethods(s apiServicePlan, repo bizrepo.Interface) []string {
	blocks := []string{}
	for _, rpc := range s.RPCs {
		if rpc.Annotation == "" {
			continue
		}
		method, ok := repoMethod([]bizrepo.Interface{repo}, rpc.Annotation)
		if !ok {
			continue
		}
		var b strings.Builder
		b.WriteString("// " + rpc.Name + " " + rpcDoc(rpc) + "\n")
		fmt.Fprintf(&b, "func (uc *%sUsecase) %s(ctx context.Context%s) %s {\n", s.Base, rpc.Name, argsDecl(method), trimmedResults(method))
		fmt.Fprintf(&b, "\treturn uc.repo.%s(ctx", method.Name)
		for _, arg := range method.Args {
			fmt.Fprintf(&b, ", %s", arg.Name)
		}
		b.WriteString(")\n")
		b.WriteString("}\n")
		blocks = append(blocks, b.String())
	}
	return blocks
}

// argsDecl renders one method's argument list: ", ID int64, m *Store".
func argsDecl(method bizrepo.Method) string {
	args := []string{}
	for _, arg := range method.Args {
		args = append(args, fmt.Sprintf(", %s %s", arg.Name, arg.Type))
	}
	return strings.Join(args, "")
}

// trimmedResults strips a trailing brace from one results clause.
func trimmedResults(method bizrepo.Method) string {
	return strings.TrimSuffix(strings.TrimSpace(method.Results), "}")
}

// rpcDoc renders one RPC doc comment.
func rpcDoc(rpc apiRPCPlan) string {
	return "调用链到 " + strings.Split(rpc.Annotation, ".")[1] + " 为止；data 的实现归 data 模块。"
}

// renderServiceHeader renders the header of one annotated service's service
// file: package, imports, struct and constructor.
func renderServiceHeader(s apiServicePlan, repo bizrepo.Interface) string {
	imports := []string{"\"context\""}
	imports = append(imports, fmt.Sprintf("v1 %q", s.Module+"/api/"+s.AppName+"/v1"))
	imports = append(imports, fmt.Sprintf("%q", s.Module+"/app/"+s.AppLayer+"/"+s.AppName+"/internal/biz"))
	if serviceConvertsTimestamps(s) {
		imports = append(imports, "\"google.golang.org/protobuf/types/known/timestamppb\"")
	}
	var b strings.Builder
	b.WriteString("// Package service 是传输层：只做校验与协议转换，业务在 biz。\n")
	b.WriteString("package service\n\n")
	b.WriteString("import (\n")
	for _, imp := range imports {
		b.WriteString("\t" + imp + "\n")
	}
	b.WriteString(")\n\n")
	fmt.Fprintf(&b, "// %s 实现生成的传输接口。\n", s.Service)
	fmt.Fprintf(&b, "type %s struct {\n", s.Service)
	fmt.Fprintf(&b, "\tv1.Unimplemented%sServer\n", s.Service)
	fmt.Fprintf(&b, "\tuc *biz.%sUsecase\n", s.Base)
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// New%s 装配服务实现。\n", s.Service)
	fmt.Fprintf(&b, "func New%s(uc *biz.%sUsecase) *%s {\n", s.Service, s.Base, s.Service)
	fmt.Fprintf(&b, "\treturn &%s{uc: uc}\n", s.Service)
	b.WriteString("}\n\n")
	return b.String()
}

// renderServiceMethods renders the handler blocks of one annotated service:
// one handler per annotated RPC plus the entity converters they reference.
func renderServiceMethods(s apiServicePlan, repo bizrepo.Interface) ([]string, error) {
	entities := map[string]struct{}{}
	blocks := []string{}
	for _, rpc := range s.RPCs {
		if rpc.Annotation == "" {
			continue
		}
		if _, ok := repoMethod([]bizrepo.Interface{repo}, rpc.Annotation); !ok {
			return nil, fmt.Errorf("annotation target %s no longer resolves", rpc.Annotation)
		}
		var b strings.Builder
		renderAnnotatedHandler(&b, s, rpc, repo, entities)
		blocks = append(blocks, b.String())
	}
	for _, name := range sortedKeys(entities) {
		blocks = append(blocks, renderConverters(name, s.Messages[name], repo.EntityFields))
	}
	if hasUpdateRPC(s) && len(repo.EntityFields) > 0 {
		if name := reprEntityName(s, repo); name != "" {
			blocks = append(blocks, renderUpdateMaskApplier(name, s.Messages[name], repo.EntityFields))
		}
	}
	return blocks, nil
}

// renderAnnotatedHandler renders one annotated RPC handler: the request →
// usecase conversion, the call, and the response.
func renderAnnotatedHandler(b *strings.Builder, s apiServicePlan, rpc apiRPCPlan, repo bizrepo.Interface, entities map[string]struct{}) error {
	method, ok := repoMethod([]bizrepo.Interface{repo}, rpc.Annotation)
	if !ok {
		return fmt.Errorf("annotation target %s no longer resolves", rpc.Annotation)
	}
	req := s.Messages[rpc.Request]
	resp := s.Messages[rpc.Response]

	b.WriteString("// " + rpc.Name + " " + rpcDoc(rpc) + "\n")
	fmt.Fprintf(b, "func (s *%s) %s(ctx context.Context, req *v1.%s) (*v1.%s, error) {\n", s.Service, rpc.Name, rpc.Request, rpc.Response)

	switch verbKind(rpc.Name) {
	case "get":
		arg := firstArgName(method)
		field := argReqField(req, arg)
		fmt.Fprintf(b, "\tm, err := s.uc.%s(ctx, req.%s())\n", rpc.Name, naming.GoGetterName(field.Name))
		b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
		if msg := wrappedMessageName(s, rpc); msg != "" {
			entities[msg] = struct{}{}
			fmt.Fprintf(b, "\treturn &v1.%s{%s: %sToProto(m)}, nil\n", rpc.Response, naming.GoFieldName(resp[0].Name), naming.LowerFirst(msg))
		} else {
			b.WriteString("\treturn &v1." + rpc.Response + "{}, nil\n")
		}
	case "create":
		if msg := entityMessageNameOf(s, rpc); msg != "" {
			entities[msg] = struct{}{}
			fmt.Fprintf(b, "\tm := %sFromProto(req.%s())\n", naming.LowerFirst(msg), naming.GoGetterName(req[0].Name))
			fmt.Fprintf(b, "\tif err := s.uc.%s(ctx, m); err != nil {\n", rpc.Name)
			b.WriteString("\t\treturn nil, err\n\t}\n")
			if len(resp) > 0 && isEntityMessageField(resp[0]) && strings.TrimPrefix(resp[0].Type, ".") == msg {
				fmt.Fprintf(b, "\treturn &v1.%s{%s: %sToProto(m)}, nil\n", rpc.Response, naming.GoFieldName(resp[0].Name), naming.LowerFirst(msg))
			} else {
				b.WriteString("\treturn &v1." + rpc.Response + "{}, nil\n")
			}
		} else {
			fmt.Fprintf(b, "\tif err := s.uc.%s(ctx); err != nil {\n", rpc.Name)
			b.WriteString("\t\treturn nil, err\n\t}\n")
			b.WriteString("\treturn &v1." + rpc.Response + "{}, nil\n")
		}
	case "list":
		b.WriteString("\tpage, err := s.uc." + rpc.Name + "(ctx, req.GetPageSize(), req.GetPageToken())\n")
		b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
		if msg := responseEntityName(resp); msg != "" {
			entities[msg] = struct{}{}
			b.WriteString("\titems := make([]*v1." + msg + ", 0, len(page.Items))\n")
			b.WriteString("\tfor i := range page.Items {\n\t\titems = append(items, " + naming.LowerFirst(msg) + "ToProto(&page.Items[i]))\n\t}\n")
			fmt.Fprintf(b, "\treturn &v1.%s{Items: items, NextToken: page.NextToken}, nil\n", rpc.Response)
		} else {
			b.WriteString("\treturn &v1." + rpc.Response + "{}, nil\n")
		}
	case "update":
		if hasGetRPC(s) {
			idField := updateIDField(req)
			idExpr := "req." + naming.GoGetterName(req[0].Name) + "().GetId()"
			if idField.Name != "" && idField.Name != req[0].Name {
				idExpr = "req." + naming.GoGetterName(idField.Name) + "()"
			}
			b.WriteString("\tm, err := s.uc.Get" + s.Base + "(ctx, " + idExpr + ")\n")
			b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
			b.WriteString("\t" + maskApplierName(s.Base) + "(m, req." + naming.GoGetterName(req[0].Name) + "(), req.GetUpdateMask().GetPaths())\n")
			fmt.Fprintf(b, "\tif err := s.uc.%s(ctx, m); err != nil {\n", rpc.Name)
			b.WriteString("\t\treturn nil, err\n\t}\n")
			if msg := wrappedMessageName(s, rpc); msg != "" {
				entities[msg] = struct{}{}
				fmt.Fprintf(b, "\treturn &v1.%s{%s: %sToProto(m)}, nil\n", rpc.Response, naming.GoFieldName(resp[0].Name), naming.LowerFirst(msg))
			} else {
				b.WriteString("\treturn &v1." + rpc.Response + "{}, nil\n")
			}
		} else {
			b.WriteString("\t// TODO 手写业务：Update 无对应的 Get 用例时由调用方补全。\n")
			b.WriteString("\treturn &v1." + rpc.Response + "{}, nil\n")
		}
	case "delete":
		arg := firstArgName(method)
		field := argReqField(req, arg)
		fmt.Fprintf(b, "\tif err := s.uc.%s(ctx, req.%s()); err != nil {\n", rpc.Name, naming.GoGetterName(field.Name))
		b.WriteString("\t\treturn nil, err\n\t}\n")
		b.WriteString("\treturn &v1." + rpc.Response + "{}, nil\n")
	default:
		// Annotated but non-CRUD: the chain calls the Repo through the usecase.
		args := []string{}
		for _, arg := range method.Args {
			if field := argReqField(req, arg.Name); field.Name != "" {
				args = append(args, "req."+naming.GoGetterName(field.Name)+"()")
			}
		}
		fmt.Fprintf(b, "\t_, err := s.uc.%s(ctx%s)\n", rpc.Name, strings.Join(args, ", "))
		b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
		b.WriteString("\treturn &v1." + rpc.Response + "{}, nil\n")
	}
	b.WriteString("}\n\n")
	return nil
}

// hasGetRPC reports whether one service carries a Get RPC.
func hasGetRPC(s apiServicePlan) bool {
	for _, rpc := range s.RPCs {
		if verbKind(rpc.Name) == "get" {
			return true
		}
	}
	return false
}

// reprEntityName resolves the entity message name of one annotated service:
// the wrapped message of its Get response, falling back to the Create request
// entity.
func reprEntityName(s apiServicePlan, repo bizrepo.Interface) string {
	for _, rpc := range s.RPCs {
		if msg := wrappedMessageName(s, rpc); msg != "" {
			return msg
		}
		if msg := entityMessageNameOf(s, rpc); msg != "" {
			return msg
		}
	}
	if repo.Entity != "" {
		return repo.Entity
	}
	return ""
}

// maskApplierName derives the update-mask applier function name: Store ->
// applyStoreUpdateMask.
func maskApplierName(base string) string {
	return "apply" + base + "UpdateMask"
}

// renderConverters renders the entity converters of one proto message as a
// block: the biz struct fields map onto the message's proto snake fields;
// nullable scalars keep their pointers and convert conditionally.
func renderConverters(message string, fields []proto.Field, entityFields []bizrepo.Field) string {
	if len(fields) == 0 {
		return ""
	}
	var b strings.Builder
	entity := naming.LowerFirst(message)
	b.WriteString("// " + message + "ToProto 把领域结构转换为契约实体。\n")
	fmt.Fprintf(&b, "func %sToProto(m *biz.%s) *v1.%s {\n", entity, message, message)
	b.WriteString("\tif m == nil {\n\t\treturn nil\n\t}\n")
	b.WriteString("\tout := &v1." + message + "{}\n")
	for _, field := range fields {
		assignToProto(&b, field, entityFields, "out")
	}
	b.WriteString("\treturn out\n")
	b.WriteString("}\n\n")

	b.WriteString("// " + message + "FromProto 把契约实体转换为领域结构。\n")
	fmt.Fprintf(&b, "func %sFromProto(p *v1.%s) *biz.%s {\n", entity, message, message)
	b.WriteString("\tif p == nil {\n\t\treturn nil\n\t}\n")
	b.WriteString("\tout := &biz." + message + "{}\n")
	for _, field := range fields {
		assignFromProto(&b, field, entityFields, "out")
	}
	b.WriteString("\treturn out\n")
	b.WriteString("}\n\n")
	return b.String()
}

// wrappedMessageName resolves the wrapped entity message of one response:
// GetStoreResponse{Store store} -> Store.
func wrappedMessageName(s apiServicePlan, rpc apiRPCPlan) string {
	resp := s.Messages[rpc.Response]
	if len(resp) > 0 && isEntityMessageField(resp[0]) {
		return strings.TrimPrefix(resp[0].Type, ".")
	}
	return ""
}

// entityMessageNameOf resolves the entity message of one request: the
// CreateStoreRequest{Store store} field.
func entityMessageNameOf(s apiServicePlan, rpc apiRPCPlan) string {
	req := s.Messages[rpc.Request]
	if len(req) > 0 && isEntityMessageField(req[0]) {
		return strings.TrimPrefix(req[0].Type, ".")
	}
	return ""
}

// assignToProto renders one biz → proto field assignment.
func assignToProto(b *strings.Builder, field proto.Field, entityFields []bizrepo.Field, target string) {
	goName := naming.GoFieldName(field.Name)
	goType := goTypeOf(entityFields, field.Name)
	fieldPath := target + "." + protoFieldName(field)
	switch goType {
	case "*string", "*bool", "*int32", "*int64":
		// Nullable scalars keep their pointers: a nil biz field stays the
		// proto zero value.
		b.WriteString("\tif m." + goName + " != nil {\n\t\t" + fieldPath + " = *m." + goName + "\n\t}\n")
	case "*time.Time":
		b.WriteString("\tif m." + goName + " != nil {\n\t\t" + fieldPath + " = timestamppb.New(*m." + goName + ")\n\t}\n")
	default:
		b.WriteString("\t" + fieldPath + " = m." + goName + "\n")
	}
}

// assignFromProto renders one proto → biz field assignment.
func assignFromProto(b *strings.Builder, field proto.Field, entityFields []bizrepo.Field, target string) {
	goName := naming.GoFieldName(field.Name)
	goType := goTypeOf(entityFields, field.Name)
	expr := target + "." + goName + " = p." + naming.GoGetterName(field.Name) + "()"
	switch goType {
	case "*string":
		b.WriteString("\tv := p." + naming.GoGetterName(field.Name) + "()\n\t" + target + "." + goName + " = &v\n")
	case "*bool", "*int32", "*int64":
		b.WriteString("\tval := p." + naming.GoGetterName(field.Name) + "()\n\t" + target + "." + goName + " = &val\n")
	case "*time.Time":
		b.WriteString("\tif ts := p." + naming.GoGetterName(field.Name) + "(); ts != nil {\n\t\tt := ts.AsTime()\n\t\t" + target + "." + goName + " = &t\n\t}\n")
	default:
		b.WriteString("\t" + expr + "\n")
	}
}

// goTypeOf resolves the biz Go type of one proto field.
func goTypeOf(entityFields []bizrepo.Field, protoName string) string {
	for _, field := range entityFields {
		if naming.ProtoFieldName(field.Name) == protoName {
			return field.Type
		}
	}
	return "string"
}

// protoFieldName derives the protobuf Go field name of one proto field:
// "store_id" -> StoreId (the literal key of generated struct literals).
func protoFieldName(field proto.Field) string {
	return strings.TrimPrefix(naming.GoGetterName(field.Name), "Get")
}

// hasTimestampField reports whether one message carries a timestamp field.
func hasTimestampField(fields []proto.Field) bool {
	for _, field := range fields {
		if field.Type == "google.protobuf.Timestamp" {
			return true
		}
	}
	return false
}

// hasUpdateRPC reports whether one service carries an Update RPC, which
// needs the local update-mask applier for update_mask semantics.
func hasUpdateRPC(s apiServicePlan) bool {
	for _, rpc := range s.RPCs {
		if verbKind(rpc.Name) == "update" {
			return true
		}
	}
	return false
}

// serviceConvertsTimestamps reports whether any referenced entity message
// carries a timestamp field, which needs the timestamppb import.
func serviceConvertsTimestamps(s apiServicePlan) bool {
	for _, rpc := range s.RPCs {
		if rpc.Annotation == "" {
			continue
		}
		for _, msg := range []string{wrappedMessageName(s, rpc), entityMessageNameOf(s, rpc)} {
			if msg != "" && hasTimestampField(s.Messages[msg]) {
				return true
			}
		}
		if resp := responseEntityName(s.Messages[rpc.Response]); resp != "" && hasTimestampField(s.Messages[resp]) {
			return true
		}
	}
	return false
}

// responseEntityName resolves the repeated entity type of a List response:
// ListStoresResponse{ repeated Store items } -> Store.
func responseEntityName(resp []proto.Field) string {
	if len(resp) == 0 {
		return ""
	}
	typ := strings.TrimSpace(resp[0].Type)
	typ = strings.TrimPrefix(typ, "repeated ")
	if isEntityMessageField(proto.Field{Name: resp[0].Name, Type: typ}) {
		return strings.TrimPrefix(typ, ".")
	}
	return ""
}

// isEntityMessageField reports whether one response field wraps the entity
// message: "Store store" (not a scalar).
func isEntityMessageField(field proto.Field) bool {
	return field.Type != "string" && field.Type != "int32" && field.Type != "int64" &&
		field.Type != "bool" && !strings.HasPrefix(field.Type, "repeated")
}

// firstArgName returns the first argument name of one Repo method: the
// primary key of Get/Delete chains.
func firstArgName(method bizrepo.Method) string {
	if len(method.Args) > 0 {
		return method.Args[0].Name
	}
	return ""
}

// argReqField finds the request message field one Repo arg binds to: arg
// "storeID" binds to the field "store_id"; the comparison is case-safe
// because Go names and proto snake names differ only in case.
func argReqField(req []proto.Field, arg string) proto.Field {
	for _, field := range req {
		if strings.EqualFold(naming.GoFieldName(field.Name), arg) {
			return field
		}
	}
	return proto.Field{}
}

// updateIDField finds the primary key field of an Update request.
func updateIDField(req []proto.Field) proto.Field {
	for _, field := range req {
		if field.Name == "id" {
			return field
		}
	}
	return proto.Field{}
}

// verbKind classifies an RPC by its proto verb.
func verbKind(name string) string {
	switch {
	case strings.HasPrefix(name, "Get") && !strings.HasSuffix(name, "ByID"):
		return "get"
	case strings.HasPrefix(name, "Create"):
		return "create"
	case strings.HasPrefix(name, "List"):
		return "list"
	case strings.HasPrefix(name, "Update"):
		return "update"
	case strings.HasPrefix(name, "Delete"):
		return "delete"
	default:
		return "other"
	}
}

// sortedKeys returns the sorted keys of one map.
func sortedKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// renderBizSkeleton renders the biz usecase file of one unannotated service:
// compilable TODO skeletons with request-derived signatures.
func renderBizSkeleton(s apiServicePlan) (string, error) {
	var b strings.Builder
	b.WriteString("// Package biz 是用例与纯逻辑层：复杂业务的手写骨架，复杂逻辑不进生成器。\n")
	b.WriteString("package biz\n\n")
	b.WriteString("import (\n\t\"context\"\n)\n\n")
	fmt.Fprintf(&b, "// %sUsecase 是 %s 的用例骨架：TODO 手写业务。\n", s.Base, s.Base)
	fmt.Fprintf(&b, "type %sUsecase struct{}\n\n", s.Base)
	fmt.Fprintf(&b, "// New%sUsecase 装配用例。\n", s.Base)
	fmt.Fprintf(&b, "func New%sUsecase() *%sUsecase { return &%sUsecase{} }\n\n", s.Base, s.Base, s.Base)
	for _, rpc := range s.RPCs {
		b.WriteString("// " + rpc.Name + " TODO 手写业务。\n")
		results := skeletonResultTypes(s.Messages[rpc.Response])
		fmt.Fprintf(&b, "func (uc *%sUsecase) %s(ctx context.Context%s) (%s) {\n", s.Base, rpc.Name, skeletonArgs(s.Messages[rpc.Request]), skeletonResult(results))
		b.WriteString("\t// TODO 手写业务。\n\treturn " + skeletonReturn(results) + "\n")
		b.WriteString("}\n\n")
	}
	return b.String(), nil
}

// skeletonArgs derives one skeleton method's args from its request message.
func skeletonArgs(req []proto.Field) string {
	args := []string{}
	for _, field := range req {
		typ := strings.TrimPrefix(field.Type, "optional ")
		switch typ {
		case "string", "int32", "int64", "bool":
			args = append(args, fmt.Sprintf(", %s %s", naming.LowerFirst(naming.GoFieldName(field.Name)), typ))
		}
	}
	return strings.Join(args, "")
}

// skeletonResultTypes maps one response message onto the usecase's Go result
// types. Scalars keep their type; bytes becomes []byte; every other shape
// (message, enum, repeated) becomes any so the TODO skeleton compiles and the
// business slice types it by hand.
func skeletonResultTypes(resp []proto.Field) []string {
	types := make([]string, 0, len(resp))
	for _, field := range resp {
		typ := strings.TrimPrefix(field.Type, "optional ")
		switch typ {
		case "string", "bool", "int32", "int64", "uint32", "uint64", "float", "double":
			types = append(types, typ)
		case "bytes":
			types = append(types, "[]byte")
		default:
			types = append(types, "any")
		}
	}
	return types
}

// skeletonResult renders the result tuple of one skeleton method.
func skeletonResult(types []string) string {
	if len(types) == 0 {
		return "error"
	}
	return strings.Join(types, ", ") + ", error"
}

// skeletonReturn renders the zero return of one skeleton method.
func skeletonReturn(types []string) string {
	if len(types) == 0 {
		return "nil"
	}
	zeros := make([]string, 0, len(types)+1)
	for _, typ := range types {
		switch typ {
		case "string":
			zeros = append(zeros, `""`)
		case "bool":
			zeros = append(zeros, "false")
		case "[]byte", "any":
			zeros = append(zeros, "nil")
		default:
			zeros = append(zeros, "0")
		}
	}
	return strings.Join(zeros, ", ") + ", nil"
}

// renderServiceSkeleton renders the service file of one unannotated service:
// compilable TODO skeletons per RPC.
func renderServiceSkeleton(s apiServicePlan) (string, error) {
	var b strings.Builder
	b.WriteString("// Package service 是传输层：复杂业务的手写骨架。\n")
	b.WriteString("package service\n\n")
	b.WriteString("import (\n")
	b.WriteString("\t\"context\"\n\n")
	fmt.Fprintf(&b, "\tv1 \"%s/api/%s/v1\"\n", s.Module, s.AppName)
	b.WriteString("\n")
	fmt.Fprintf(&b, "\t\"%s/app/%s/%s/internal/biz\"\n", s.Module, s.AppLayer, s.AppName)
	b.WriteString(")\n\n")
	fmt.Fprintf(&b, "// %s 实现生成的传输接口。\n", s.Service)
	fmt.Fprintf(&b, "type %s struct {\n", s.Service)
	fmt.Fprintf(&b, "\tv1.Unimplemented%sServer\n", s.Service)
	fmt.Fprintf(&b, "\tuc *biz.%sUsecase\n", s.Base)
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// New%s 装配服务实现。\n", s.Service)
	fmt.Fprintf(&b, "func New%s(uc *biz.%sUsecase) *%s {\n", s.Service, s.Base, s.Service)
	fmt.Fprintf(&b, "\treturn &%s{uc: uc}\n", s.Service)
	b.WriteString("}\n\n")
	for _, rpc := range s.RPCs {
		b.WriteString("// " + rpc.Name + " TODO 手写业务。\n")
		fmt.Fprintf(&b, "func (s *%s) %s(ctx context.Context, req *v1.%s) (*v1.%s, error) {\n", s.Service, rpc.Name, rpc.Request, rpc.Response)
		b.WriteString("\t// TODO 手写业务：调用 biz." + s.Base + "Usecase。" + rpc.Name + "。\n")
		fmt.Fprintf(&b, "\treturn &v1.%s{}, nil\n", rpc.Response)
		b.WriteString("}\n\n")
	}
	return b.String(), nil
}

// renderUpdateMaskApplier renders the update_mask applier of one entity: the
// service layer applies only the masked fields of the request entity (proto)
// onto the fetched entity (biz), bridging nullable biz pointers and proto
// values.
func renderUpdateMaskApplier(entity string, fields []proto.Field, entityFields []bizrepo.Field) string {
	var b strings.Builder
	fmt.Fprintf(&b, "// apply%sUpdateMask 把 update_mask 指定的字段写入已取回的实体。\n", entity)
	fmt.Fprintf(&b, "func apply%sUpdateMask(m *biz.%s, patch *v1.%s, paths []string) {\n", entity, entity, entity)
	b.WriteString("	for _, path := range paths {\n")
	b.WriteString("		switch path {\n")
	for _, field := range fields {
		bizName := naming.GoFieldName(field.Name)
		protoName := protoFieldName(field)
		switch goTypeOf(entityFields, field.Name) {
		case "*string":
			b.WriteString("		case \"" + field.Name + "\":\n")
			b.WriteString("			if patch." + protoName + " != \"\" {\n				e := patch." + protoName + "\n				m." + bizName + " = &e\n			}\n")
		case "*bool", "*int32", "*int64":
			b.WriteString("		case \"" + field.Name + "\":\n")
			b.WriteString("			if patch." + protoName + " {\n				e := patch." + protoName + "\n				m." + bizName + " = &e\n			}\n")
		case "*time.Time":
			b.WriteString("		case \"" + field.Name + "\":\n")
			b.WriteString("			if ts := patch." + protoName + "; ts != nil {\n				t := ts.AsTime()\n				m." + bizName + " = &t\n			}\n")
		default:
			b.WriteString("		case \"" + field.Name + "\":\n")
			b.WriteString("			m." + bizName + " = patch." + protoName + "\n")
		}
	}
	b.WriteString("		}\n	}\n")
	b.WriteString("}\n\n")
	return b.String()
}
