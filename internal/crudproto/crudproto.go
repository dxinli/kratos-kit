// Package crudproto renders the standard CRUD proto of one Repo: the entity
// message derived from the biz struct and the five conventional RPCs, each
// annotated to the Repo method the API chain calls. gen proto owns the
// generated file; gen api reads the contract and never renders it.
package crudproto

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dxinli/kratos-kit/internal/naming"
	"github.com/dxinli/kratos-kit/internal/proto"
	bizrepo "github.com/dxinli/kratos-kit/internal/repo"
)

// ServiceName is the proto service name of one entity: Store -> StoreService.
func ServiceName(entity string) string { return entity + "Service" }

// FileOf derives the project-relative proto file of one entity: store.proto.
func FileOf(appName, entity string) string {
	return filepath.ToSlash(filepath.Join("api", appName, "v1", naming.LowerFirst(entity)+".proto"))
}

// Render renders the standard CRUD proto of one entity: the entity message
// from the biz struct, and the five CRUD RPCs annotated to the Repo.
func Render(appName, module string, repo bizrepo.Interface) (string, error) {
	entity := repo.Entity
	if entity == "" {
		return "", fmt.Errorf("repo %s returns no entity struct", repo.Name)
	}
	fields := make([]proto.Field, 0, len(repo.EntityFields))
	for _, field := range repo.EntityFields {
		typ, ok := entityProtoType(field.Type)
		if !ok {
			return "", fmt.Errorf("entity %s field %s: unsupported type %s for proto generation", entity, field.Name, field.Type)
		}
		fields = append(fields, proto.Field{Name: naming.ProtoFieldName(field.Name), Type: typ})
	}
	if len(fields) == 0 {
		return "", fmt.Errorf("entity %s carries no proto-able fields", entity)
	}
	sorted := crudFieldOrder(fields)
	pk := primaryProtoField(sorted)
	plural := entity + "s"
	entityLower := naming.LowerFirst(entity)
	serviceName := ServiceName(entity)

	var b strings.Builder
	b.Grow(1024)
	b.WriteString("syntax = \"proto3\";\n\npackage ")
	b.WriteString(naming.ProtoPkg(appName))
	b.WriteString(".v1;\n\n")
	b.WriteString("import \"buf/validate/validate.proto\";\n")
	if usesTimestamp(sorted) {
		b.WriteString("import \"google/protobuf/timestamp.proto\";\n")
	}
	b.WriteString("import \"google/protobuf/field_mask.proto\";\n")
	b.WriteString("\noption go_package = \"")
	b.WriteString(module)
	b.WriteString("/api/")
	b.WriteString(appName)
	b.WriteString("/v1;v1\";\n\n")

	fmt.Fprintf(&b, "// %s 是 %s 的标准 CRUD 契约：Create / Get / List / Update / Delete，\n", entity, entity)
	fmt.Fprintf(&b, "// 每条 rpc 的 // repo: 注解指向 biz/repo.go 的 %s.%s，service 层按注解\n", repo.Name, crudRepoMethod(entity))
	fmt.Fprintf(&b, "// 生成 service → usecase → Repo 调用链。\n")
	b.WriteString("service ")
	b.WriteString(serviceName)
	b.WriteString(" {\n")
	for _, rpc := range crudRPCs(entity) {
		fmt.Fprintf(&b, "  // repo: %s.%s\n", repo.Name, rpc.method)
		fmt.Fprintf(&b, "  rpc %s(%s) returns (%s);\n", rpc.name, rpc.request, rpc.response)
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "message %s {\n", entity)
	for i, field := range sorted {
		validate := ""
		if field.Name == pk.Name {
			validate = " [(buf.validate.field)." + pkValidateRule(field.Type) + "]"
		}
		fmt.Fprintf(&b, "  %s %s = %d%s;\n", field.Type, field.Name, i+1, validate)
	}
	b.WriteString("}\n\n")

	// Create: the request carries the entity; the response returns it.
	fmt.Fprintf(&b, "message Create%sRequest {\n", entity)
	fmt.Fprintf(&b, "  %s %s = 1 [(buf.validate.field).required = true];\n", entity, entityLower)
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "message Create%sResponse {\n", entity)
	fmt.Fprintf(&b, "  %s %s = 1;\n", entity, entityLower)
	b.WriteString("}\n\n")

	// Get: the request carries the primary key.
	fmt.Fprintf(&b, "message Get%sRequest {\n", entity)
	fmt.Fprintf(&b, "  %s %s = 1 [(buf.validate.field).required = true];\n", pk.Type, pk.Name)
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "message Get%sResponse {\n", entity)
	fmt.Fprintf(&b, "  %s %s = 1;\n", entity, entityLower)
	b.WriteString("}\n\n")

	// List: page_size + page_token, keyset by the primary key.
	fmt.Fprintf(&b, "message List%sRequest {\n", plural)
	b.WriteString("  int32 page_size = 1 [(buf.validate.field).int32.gt = 0];\n")
	b.WriteString("  string page_token = 2;\n")
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "message List%sResponse {\n", plural)
	fmt.Fprintf(&b, "  repeated %s items = 1;\n", entity)
	b.WriteString("  string next_token = 2;\n")
	b.WriteString("}\n\n")

	// Update: the entity plus an update_mask; the service applies fieldmask
	// semantics before the Update call.
	fmt.Fprintf(&b, "message Update%sRequest {\n", entity)
	fmt.Fprintf(&b, "  %s %s = 1 [(buf.validate.field).required = true];\n", entity, entityLower)
	b.WriteString("  google.protobuf.FieldMask update_mask = 2;\n")
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "message Update%sResponse {\n", entity)
	fmt.Fprintf(&b, "  %s %s = 1;\n", entity, entityLower)
	b.WriteString("}\n\n")

	// Delete: the request carries the primary key only.
	fmt.Fprintf(&b, "message Delete%sRequest {\n", entity)
	fmt.Fprintf(&b, "  %s %s = 1 [(buf.validate.field).required = true];\n", pk.Type, pk.Name)
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "message Delete%sResponse {\n", entity)
	b.WriteString("}\n\n")
	return b.String(), nil
}

// crudRPCs lists the five standard CRUD RPCs of one entity.
func crudRPCs(entity string) []struct{ name, request, response, method string } {
	return []struct{ name, request, response, method string }{
		{"Create" + entity, "Create" + entity + "Request", "Create" + entity + "Response", "Create"},
		{"Get" + entity, "Get" + entity + "Request", "Get" + entity + "Response", "FindByID"},
		{"List" + entity + "s", "List" + entity + "sRequest", "List" + entity + "sResponse", "List"},
		{"Update" + entity, "Update" + entity + "Request", "Update" + entity + "Response", "Update"},
		{"Delete" + entity, "Delete" + entity + "Request", "Delete" + entity + "Response", "Delete"},
	}
}

// crudRepoMethod maps one CRUD verb's proto rpc to its Repo method name.
func crudRepoMethod(_ string) string { return "FindByID" }

// crudFieldOrder orders one entity's proto fields: the primary key first
// (field number 1 by convention), the rest sorted for stable numbers.
func crudFieldOrder(fields []proto.Field) []proto.Field {
	out := slices.Clone(fields)
	pk := primaryProtoField(out)
	slices.SortStableFunc(out, func(a, b proto.Field) int { return strings.Compare(a.Name, b.Name) })
	if len(out) > 1 && out[0].Name != pk.Name {
		for i, field := range out {
			if field.Name == pk.Name {
				ordered := make([]proto.Field, 0, len(out))
				ordered = append(ordered, field)
				ordered = append(ordered, out[:i]...)
				ordered = append(ordered, out[i+1:]...)
				return ordered
			}
		}
	}
	return out
}

// entityProtoType maps one biz Go field type to its proto type; ok is false
// for types kit cannot render into a proto field.
func entityProtoType(goType string) (string, bool) {
	switch typ := strings.TrimSpace(goType); typ {
	case "string", "int32", "int64", "bool", "uint32", "uint64", "float32", "float64", "int":
		return typ, true
	case "*string":
		return "string", true
	case "*bool":
		return "bool", true
	case "*int32":
		return "int32", true
	case "*int64":
		return "int64", true
	case "*time.Time":
		return "google.protobuf.Timestamp", true
	default:
		return "", false
	}
}

// primaryProtoField finds the primary key field of one entity message: the
// pk convention prefers "id", then "<entity>_id".
func primaryProtoField(fields []proto.Field) proto.Field {
	for _, field := range fields {
		if field.Name == "id" {
			return field
		}
	}
	base := entityBase(fields) + "_id"
	for _, field := range fields {
		if field.Name == base {
			return field
		}
	}
	return fields[0]
}

// entityBase derives the entity base name of one field set.
func entityBase(fields []proto.Field) string {
	if len(fields) == 0 {
		return ""
	}
	name := fields[0].Name
	if base, _, ok := strings.Cut(name, "_"); ok {
		return base
	}
	return name
}

// usesTimestamp reports whether any field serializes as a timestamp.
func usesTimestamp(fields []proto.Field) bool {
	for _, field := range fields {
		if field.Type == "google.protobuf.Timestamp" {
			return true
		}
	}
	return false
}

// pkValidateRule derives the buf.validate rule of one primary key field.
func pkValidateRule(protoType string) string {
	switch protoType {
	case "int64":
		return "int64.gt = 0"
	case "int32":
		return "int32.gt = 0"
	case "string":
		return "string = {min_len: 1}"
	default:
		return ""
	}
}
