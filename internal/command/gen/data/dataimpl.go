package data

import (
	"bytes"
	"fmt"
	"go/format"
	"strings"
	"text/template"
)

// dataImplTemplate renders internal/data/<table>.go: the sqlcgen-backed Repo
// implementation of one table's CRUD.
const dataImplTemplate = `// Package data 的数据访问（文件级归属：data 拥有 internal/data/<table>.go）：
// sqlc 查询 + biz.Repo 实现的表 {{.Table}}。
package data

import (
{{.ImportBlock}}
	"{{.Module}}/{{.AppDir}}/internal/biz"
	{{.PgxImport}}
	"{{.Module}}/{{.AppDir}}/internal/data/sqlcgen"
)

// {{.ImplName}} 用 sqlcgen 的查询实现 biz.{{.StructName}}Repo。
type {{.ImplName}} struct {
	q *sqlcgen.Queries
}

// New{{.StructName}}Repo 构造 {{.Table}} 的仓储实现。
func New{{.StructName}}Repo(d *Data) biz.{{.StructName}}Repo {
	return &{{.ImplName}}{q: sqlcgen.New(d.db)}
}

// FindByID 按主键取一行；不存在时 sqlc 返回 sql.ErrNoRows。
func (r *{{.ImplName}}) FindByID(ctx context.Context, {{.PkArg}} {{.PkType}}) (*biz.{{.StructName}}, error) {
	row, err := r.q.Get{{.StructName}}(ctx, {{.PkArg}})
	if err != nil {
		return nil, err
	}
	return toBiz{{.StructName}}(row), nil
}

// List 按主键 keyset 分页：pageToken 是上一页最后一行的主键值。
func (r *{{.ImplName}}) List(ctx context.Context, pageSize int32, pageToken string) (*biz.List{{.StructName}}Page, error) {
	cursor, err := decode{{.StructName}}Token(pageToken)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.List{{.StructName}}s(ctx, sqlcgen.List{{.StructName}}sParams{
		{{.ListPkField}}: cursor,
		Limit:     pageSize,
	})
	if err != nil {
		return nil, err
	}
	page := &biz.List{{.StructName}}Page{Items: make([]biz.{{.StructName}}, 0, len(rows))}
	for _, row := range rows {
		page.Items = append(page.Items, *toBiz{{.StructName}}(row))
	}
	if len(rows) == int(pageSize) && len(rows) > 0 {
		last := rows[len(rows)-1]
		page.NextToken = encode{{.StructName}}Token(last)
	}
	return page, nil
}

// Create 写入一行；主键为 DB 默认（identity / uuid）时调用方不传主键。
func (r *{{.ImplName}}) Create(ctx context.Context, m *biz.{{.StructName}}) error {
	_, err := r.q.Create{{.StructName}}(ctx, {{.CreateCall}})
	return err
}

// Update 覆盖非主键列；主键在 WHERE。
func (r *{{.ImplName}}) Update(ctx context.Context, m *biz.{{.StructName}}) error {
	_, err := r.q.Update{{.StructName}}(ctx, {{.UpdateCall}})
	return err
}

// Delete 按主键删除一行。
func (r *{{.ImplName}}) Delete(ctx context.Context, {{.PkArg}} {{.PkType}}) error {
	return r.q.Delete{{.StructName}}(ctx, {{.PkArg}})
}

// toBiz{{.StructName}} 把 sqlc 行转成领域结构：时间统一 *time.Time，
// UUID / Numeric 收口成 string，可空列保持指针。
func toBiz{{.StructName}}(row sqlcgen.{{.StructName}}) *biz.{{.StructName}} {
	return &biz.{{.StructName}}{
{{.BizFields}}
	}
}

{{.TokenHelpers}}
{{.SqlcHelpers}}
`

// dataImplData carries one table's render inputs.
type dataImplData struct {
	Module       string
	AppDir       string
	Table        string
	StructName   string
	ImplName     string
	PkArg        string
	PkType       string
	ImportBlock  string
	ListPkField  string
	PgxImport    string
	CreateArgs   string
	CreateCall   string
	UpdateCall   string
	BizFields    string
	TokenHelpers string
	SqlcHelpers  string
}

// renderDataImpl renders and gofmts the data implementation of one table.
func renderDataImpl(d dataImplData) (string, error) {
	tmpl, err := template.New("data_impl").Parse(dataImplTemplate)
	if err != nil {
		return "", fmt.Errorf("parse data_impl template: %v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, d); err != nil {
		return "", fmt.Errorf("render data_impl: %v", err)
	}
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return "", fmt.Errorf("gofmt data_impl: %v", err)
	}
	return string(formatted), nil
}

// stdImportBlock renders the standard-library imports the helpers pull in.
func stdImportBlock(p tablePlan) string {
	lines := []string{"\"context\""}
	if strings.Contains(p.colsTypes(), "time.Time") || strings.Contains(p.domainTypes(), "*time.Time") {
		lines = append(lines, "\"time\"")
	}
	if strings.Contains(p.colsTypes(), "pgtype.Numeric") || isIntPk(p) {
		lines = append(lines, "\"strconv\"")
	}
	block := ""
	for _, l := range lines {
		block += "\t" + l + "\n"
	}
	return block
}

// pgxImportFor renders the pgtype import when any column uses a pgtype type.
func pgxImportFor(p tablePlan) string {
	if strings.Contains(p.colsTypes(), "pgtype.") {
		return "\t\"github.com/jackc/pgx/v5/pgtype\""
	}
	return ""
}

// isIntPk reports whether the primary key is an integer type, whose keyset
// token helpers parse through strconv.
func isIntPk(p tablePlan) bool {
	switch strings.TrimSpace(strings.TrimPrefix(p.pkType, "*")) {
	case "int64", "int32":
		return true
	}
	return false
}

// domainTypes renders the biz domain types of a plan's columns.
func (p tablePlan) domainTypes() string {
	types := make([]string, 0, len(p.cols))
	for _, c := range p.cols {
		types = append(types, domainColumnType(c))
	}
	return strings.Join(types, " ")
}

// colsTypes renders the column types of a plan.
func (p tablePlan) colsTypes() string {
	types := make([]string, 0, len(p.cols))
	for _, c := range p.cols {
		types = append(types, c.Type)
	}
	return strings.Join(types, " ")
}

// conversionExpr renders the toBiz expression of one column given its sqlc
// type: enums become string, timestamps become *time.Time, UUID / Numeric
// become strings, and pgtype nullable types deconstruct through .Valid.
func conversionExpr(c modelColumn, rowField string) string {
	if c.Enum {
		if strings.HasPrefix(strings.TrimSpace(c.Type), "*") {
			return "func() *string { if " + rowField + " != nil { s := string(*" + rowField + "); return &s }; return nil }()"
		}
		return "string(" + rowField + ")"
	}
	t := strings.TrimSpace(c.Type)
	switch {
	case strings.HasPrefix(t, "*"):
		return rowField
	case t == "time.Time":
		return "&" + rowField
	case t == "pgtype.Timestamptz":
		return "func() *time.Time { if " + rowField + ".Valid { return &" + rowField + ".Time }; return nil }()"
	case t == "pgtype.Text":
		return "func() *string { if " + rowField + ".Valid { s := " + rowField + ".String; return &s }; return nil }()"
	case t == "pgtype.UUID":
		return "string(" + rowField + ")"
	case t == "pgtype.Numeric":
		return "fmt.Sprintf(\"%v\", " + rowField + ")"
	case strings.HasPrefix(t, "pgtype.Null"):
		return "func() *string { if " + rowField + ".Valid { s := string(" + rowField + ".Status); return &s }; return nil }()"
	case strings.HasPrefix(t, "sql.Null"):
		return "func() *string { if " + rowField + ".Valid { s := " + rowField + ".String; return &s }; return nil }()"
	default:
		return rowField
	}
}

// argExpr renders one params-struct field for Create/Update given the biz
// field expression and the sqlc column the query expects. A declared enum
// casts back to its sqlcgen type.
func argExpr(c modelColumn, expr string) string {
	bizType := domainColumnType(c)
	t := strings.TrimSpace(c.Type)
	switch {
	case c.Enum && bizType == "string":
		return "sqlcgen." + t + "(" + expr + ")"
	case c.Enum && bizType == "*string":
		enum := strings.TrimPrefix(t, "*")
		return "func() *sqlcgen." + enum + " { if " + expr + " == nil { return nil }; v := sqlcgen." + enum + "(*" + expr + "); return &v }()"
	case t == bizType:
		return expr
	case t == "pgtype.Text" && bizType == "*string":
		return "toText(" + expr + ")"
	case t == "pgtype.Timestamptz" && bizType == "*time.Time":
		return "toTimestamptz(" + expr + ")"
	case t == "pgtype.UUID" && bizType == "string":
		return "toUUID(" + expr + ")"
	case t == "pgtype.Numeric" && bizType == "string":
		return "toNumeric(" + expr + ")"
	default:
		return expr
	}
}
