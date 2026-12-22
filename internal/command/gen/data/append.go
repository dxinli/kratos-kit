package data

import (
	"fmt"
	"strings"

	"github.com/dxinli/kratos-kit/internal/naming"
)

// appendRepo appends the domain struct and the Repo interface of one table to
// biz/repo.go. Append-only: existing declarations of the same name are left
// untouched ( REQUIREMENTS ﾧ7: 只追加缺失的结构体、接口、方法 ).
func (r *genRun) appendRepo(content string, p tablePlan) (string, error) {
	if !strings.HasPrefix(strings.TrimSpace(content), "package ") {
		if content != "" {
			return "", fmt.Errorf("biz/repo.go has no package declaration; move hand-written ports elsewhere")
		}
		content = "package biz\n\nimport (\n\t\"context\"\n\t\"time\"\n)\n"
	}
	if strings.Contains(content, "type "+p.td.Pascal+" struct") ||
		strings.Contains(content, "type "+p.td.RepoName+" interface") {
		return content, nil
	}

	listPage := "List" + p.td.Pascal + "Page"
	repo := p.td.RepoName
	var b strings.Builder
	b.Grow(len(content) + 512)
	b.WriteString(content)
	if !strings.HasSuffix(content, "\n") {
		b.WriteString("\n")
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "// %s 是表 %s 的领域结构：主键、主数据列与 *time.Time 时间列。\n", p.td.Pascal, p.td.Table)
	fmt.Fprintf(&b, "type %s struct {\n", p.td.Pascal)
	for _, c := range p.cols {
		fmt.Fprintf(&b, "\t%s %s\n", naming.GoFieldName(c.Name), domainColumnType(c))
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// %s 是 %s 的 keyset 分页结果。\n", listPage, p.td.Pascal)
	fmt.Fprintf(&b, "type %s struct {\n\tItems []%s\n\tNextToken string\n}\n\n", listPage, p.td.Pascal)
	fmt.Fprintf(&b, "// %s 是表 %s 的仓储端口；data 的实现是 data/%s.go。\n", repo, p.td.Table, p.td.Snake)
	fmt.Fprintf(&b, "type %s interface {\n", repo)
	b.WriteString("\t// FindByID 按主键取一行；不存在时返回 sql.ErrNoRows 语义错误。\n")
	fmt.Fprintf(&b, "\tFindByID(ctx context.Context, %s %s) (*%s, error)\n", naming.GoFieldName(p.pk), domainType(p.pkType), p.td.Pascal)
	b.WriteString("\t// List 按主键 keyset 分页；pageToken 为空表示从头。\n")
	fmt.Fprintf(&b, "\tList(ctx context.Context, pageSize int32, pageToken string) (*%s, error)\n", listPage)
	b.WriteString("\t// Create 写入一行；主键为 DB 默认时由库给。\n")
	fmt.Fprintf(&b, "\tCreate(ctx context.Context, m *%s) error\n", p.td.Pascal)
	b.WriteString("\t// Update 覆盖非主键列。\n")
	fmt.Fprintf(&b, "\tUpdate(ctx context.Context, m *%s) error\n", p.td.Pascal)
	b.WriteString("\t// Delete 按主键删除一行。\n")
	fmt.Fprintf(&b, "\tDelete(ctx context.Context, %s %s) error\n", naming.GoFieldName(p.pk), domainType(p.pkType))
	b.WriteString("}\n")
	return b.String(), nil
}

// appendProviders appends one Repo constructor to the wire.NewSet call of
// data.go, additive at the providers marker: the entry lands after the marker
// and existing entries stay in place. A second call for the same table is a
// no-op.
func (r *genRun) appendProviders(content string, p tablePlan) (string, error) {
	if content == "" {
		return "", fmt.Errorf("internal/data/data.go is missing; app new must create the assembly seam first")
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	idx := indexOfMarkerLine(lines, "providers")
	if idx < 0 {
		return "", fmt.Errorf("kratos-kit:providers marker is absent from internal/data/data.go; app component add installs it")
	}
	// The Repo constructor is a same-package provider, so a bare entry
	// resolves without an import (and without an import cycle).
	entry := "New" + p.td.Pascal + "Repo"
	if strings.Contains(content, entry) {
		return content, nil
	}
	lines = insertAfterLines(lines, idx, "\t"+entry+",")
	return strings.Join(lines, "\n") + "\n", nil
}
