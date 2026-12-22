# CLAUDE.md

仓库根入口。需求见 `docs/REQUIREMENTS.md`，实现规格见 `docs/spec/`，术语见 `GLOSSARY.md`，布局/架构决策见 `docs/adr/`。

## 全局规范

- 模块 `github.com/dxinli/kratos-kit`；CLI 用 `cobra` + `pflag`。
- 命令布局：根 `main.go` 拥有命令树与 `execute` 接缝；命令实现放 `internal/command/<domain>`（`project`、`app`、`gen`、`preset`、`blueprint`、`docs`、`skills`），组包只放 `NewCommand(...)`（默认 `RunE` 为 `cmd.Help()`）并 `AddCommand`，每个叶子命令一个子包；`internal/command/**` 中不含 `internal` 段的包是命令节点，必须恰好导出一个 `NewCommand(...)`（依赖作为参数，不保留 `NewCommandWith`）；`RunE` 通过 `cmd.OutOrStdout()` / `cmd.ErrOrStderr()` 取输出流。命令子树私有的工具/资源放 `<子树>/internal/<name>`；共享领域工具放顶层 `internal/<concept>`，不得 import `internal/command/**`，出现第二个调用方再抽；不建 `internal/cli`、`internal/pkg`。`package new` / `package init` 合法，父包用别名导入。
- 应用模板与生成代码面向 Kratos v3：import `github.com/go-kratos/kratos/v3`，日志用 `log/slog`；模板与生成项目的 v3 依赖保持一致。
- 元数据：项目根 `kratos-kit.toml`，`schema = 1`；kit 是唯一写入者，人/agent 只读；写命令成功后才写元数据，失败回滚；preset 来源为可选字段，无 preset 旧项目行为不变。详见 `docs/spec/metadata.md`，消费者迁移见 `docs/migration.md`。
- 文档分工：需求变更改 `docs/REQUIREMENTS.md`，实现行为变更同步 `docs/spec/`，布局/架构决策写 `docs/adr/`，术语变更改 `GLOSSARY.md`，本文件约束变更改本文件；消费者从旧模式迁移的说明维护在 `docs/migration.md`。
- 复杂业务只出可编译骨架，不生成业务逻辑。

## 提交前本地诊断（不接入 CI 门禁）

- `gofmt -l .` 输出为空。
- `go vet ./...` 通过。
- `gopls check $(git ls-files '*.go')` 无 warning（不得留下 `writestring`、SA4000 等默认分析器告警；用 `gopls check -severity=hint $(git ls-files '*.go')` 审视拼接、循环、现代化等性能建议）。
- `golangci-lint run --max-same-issues=0 --max-issues-per-linter=0 ./...` 0 issues（errcheck / staticcheck / unused 等；不加参数会按同类上限隐藏问题）。
- `go test -race ./...` 无竞态。
- 性能敏感路径用 `go test -bench=. -benchmem -run=^$` 或 pprof 对比，避免循环内字符串拼接与多余分配。

## More Rules

- project：`.claude/rules/project.md`（`project new/init`、内建 layout 与快照）
- app new：`.claude/rules/app-new.md`（应用骨架模板、conf/server/data 骨架、Dockerfile 与 Compose）
- app component：`.claude/rules/app-component.md`（组件目录、装配缝、配置 proto、工具版本、中间件/MQ/数据组件契约）
- gen data：`.claude/rules/gen-data.md`（sqlc schema 读取、主键与类型映射、表 CRUD 与下游适配器）
- gen proto / gen api：`.claude/rules/gen-contract.md`（注解、标准 CRUD proto、生成链路与 server 注册）
- docs / preset / blueprint / 规则包 / skill：`.claude/rules/docs-preset-skill.md`（文档渲染与所有权、preset/blueprint、能力规则包激活、skill 资产）

## Agent skills

- Issue tracker: `docs/agents/issue-tracker.md`
- Triage labels: `docs/agents/triage-labels.md`
- Domain docs: `docs/agents/domain.md`
