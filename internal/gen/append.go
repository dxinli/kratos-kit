package gen

import (
	"fmt"
	"github.com/dxinli/kratos-kit/internal/naming"
	"strings"
)

// genChange is one planned gen write, in the run's write order.
type genChange struct {
	// Path is project-relative slash path of the file.
	Path string
	// Content is the file's full new content.
	Content string
	// Create reports whether the file did not exist before this run.
	Create bool
	// Kind classifies the write for the --dry-run report.
	Kind string
}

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
	b.WriteString(content)
	if !strings.HasSuffix(b.String(), "\n") {
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString("// " + p.td.Pascal + " 是表 " + p.td.Table + " 的领域结构：主键、主数据列与 *time.Time 时间列。\n")
	b.WriteString("type " + p.td.Pascal + " struct {\n")
	for _, c := range p.cols {
		b.WriteString("\t" + naming.GoFieldName(c.Name) + " " + domainType(c.Type) + "\n")
	}
	b.WriteString("}\n\n")
	b.WriteString("// " + listPage + " 是 " + p.td.Pascal + " 的 keyset 分页结果。\n")
	b.WriteString("type " + listPage + " struct {\n\tItems []" + p.td.Pascal + "\n\tNextToken string\n}\n\n")
	b.WriteString("// " + repo + " 是表 " + p.td.Table + " 的仓储端口；data 的实现是 data/" + p.td.Snake + ".go。\n")
	b.WriteString("type " + repo + " interface {\n")
	b.WriteString("\t// FindByID 按主键取一行；不存在时返回 sql.ErrNoRows 语义错误。\n")
	b.WriteString("\tFindByID(ctx context.Context, " + naming.GoFieldName(p.pk) + " " + domainType(p.pkType) + ") (*" + p.td.Pascal + ", error)\n")
	b.WriteString("\t// List 按主键 keyset 分页；pageToken 为空表示从头。\n")
	b.WriteString("\tList(ctx context.Context, pageSize int32, pageToken string) (*" + listPage + ", error)\n")
	b.WriteString("\t// Create 写入一行；主键为 DB 默认时由库给。\n")
	b.WriteString("\tCreate(ctx context.Context, m *" + p.td.Pascal + ") error\n")
	b.WriteString("\t// Update 覆盖非主键列。\n")
	b.WriteString("\tUpdate(ctx context.Context, m *" + p.td.Pascal + ") error\n")
	b.WriteString("\t// Delete 按主键删除一行。\n")
	b.WriteString("\tDelete(ctx context.Context, " + naming.GoFieldName(p.pk) + " " + domainType(p.pkType) + ") error\n")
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

// splitTopLevelArgs splits wire.NewSet arguments at top-level commas.
func splitTopLevelArgs(entries string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(entries); i++ {
		switch entries[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(entries[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(entries[start:]))
	return out
}
