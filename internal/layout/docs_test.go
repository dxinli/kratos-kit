package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLayoutCoreDocsArePresetAndComponentIndependent guards the layout cleanup
// contract: core docs/rules carry only skeleton mechanisms and generic
// constraints, without default stack terms, producer prose, conditional rule
// wording or business policy vocabulary.
func TestLayoutCoreDocsArePresetAndComponentIndependent(t *testing.T) {
	root := filepath.Join("..", "..", "layout")
	files := []string{
		"AGENTS.md",
		"GLOSSARY.md",
		"README.md",
		"docs/spec/README.md",
		"docs/spec/architecture.md",
		"docs/spec/project-management.md",
		"docs/adr/README.md",
		"docs/adr/_template.md",
		"docs/agents/rules/coding.md",
		"docs/agents/rules/engineering.md",
		"docs/agents/rules/adr.md",
	}
	forbidden := []string{
		"PostgreSQL", "RocketMQ", "rocketmq", "sqlc", "goose", "grpc-client", "outbox",
		"idempotency_key", "transaction_id", "X-Request-Id", "幂等快照", "权限点", "request_id",
		"模板与 kratos-kit 的分工", "模板、应用骨架与组件的分工", "尚未生成", "由 kratos-kit 发布版本",
		"若安装", "如果安装", "按需", "只有安装", "只有使用", "docs/agents/rules/packs/",
		"## 项目模板", "## 激活规则包", "## 消费者文档",
	}
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(data)
		for _, needle := range forbidden {
			if strings.Contains(text, needle) {
				t.Errorf("%s contains forbidden core text %q", rel, needle)
			}
		}
		for _, lower := range []string{"postgres", "postgresql", "redis", "pgx"} {
			if strings.Contains(strings.ToLower(text), lower) {
				t.Errorf("%s contains default stack term %q", rel, lower)
			}
		}
	}
	agents, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"<!-- kratos-kit:rule-packs-index -->", "<!-- kratos-kit:rule-pack-routes -->"} {
		if strings.Contains(string(agents), marker) {
			t.Errorf("layout AGENTS.md still contains insertion marker %s", marker)
		}
	}
	if !strings.Contains(string(agents), "docs/agents/rules/README.md") {
		t.Errorf("layout AGENTS.md lacks static pointer to the rules index")
	}
	for _, pack := range []string{"service-data", "messaging", "interface-client", "api-policies"} {
		if strings.Contains(string(agents), pack) {
			t.Errorf("layout AGENTS.md names capability pack %q", pack)
		}
	}
}
