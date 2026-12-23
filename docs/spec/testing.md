# 测试策略

## 单元测试

- 名称校验、注解解析、文件归属、追加式 AST、主键/类型映射、Compose 片段、命令解析。
- 元数据读写与规范化（含可选 preset 来源、旧 schema=1 无 preset 兼容、未知 key 拒绝）、组件清单校验（含 `rule_packs`、`dev` 模板路径）、工具声明与多组件合并、装配缝插入、proto 文件头/import/字段号合并、安装状态、版本策略、路径逃逸、`app list --check` 漂移、Dockerfile 渲染。
- `Data` 消息按需创建（骨架无 Data，首个数据组件创建，后续组件幂等）；下游适配器按 RPC service 命名、同名升级、`Data` 无连接 map。
- MQ 组件：`Envelope` 编解码（protobuf 与 JSON，payload 在 JSON 中均为 base64）、订阅校验与按 group 聚合、消费者 `Start` 失败传播、生产者惰性构造/启动与失败重试、`app-params` / `app-servers` 装配缝插入与订阅桩不覆盖。
- preset：manifest schema/默认值/未知 key/名称/路径逃逸/策略键类型、`extends` 合并（profile 覆盖、空列表清空、策略合并、extra_packs 并集、apps 替换）、循环/深度限制、内建 default/minimal 内容、组件层限制、`preset list/show` 输出与 JSON 形状、外部本地路径/git URL 解析（临时目录清理、不写项目）。
- blueprint：schema/未知 key/默认值、全局名称唯一、端口范围与冲突、组件存在/层限制/DAG 闭包、依赖方向与环、悬空 app/external/frontend/ADR 引用、数据所有权、策略覆盖类型、`blueprint validate` 错误集合/排序与 JSON、`blueprint plan` 步骤顺序与状态、缺省 vs 显式 `[]` 的未知语义。
- 组件项目级贡献：`dev.compose/env/script`、`gen.script/files`、`setup.script` 渲染到 `deploy/compose/dev/`、`script/gen.d/`、`script/setup.d/` 与 `gen.files`，安装幂等/缺失补齐/多应用共享/未登记冲突/`--adopt`/回滚/`--check` 漂移；layout 通用 compose、`.env.example`、`.env.ci`、`gen.mk`、`tools.mk`、`deploy.mk`、`deploy.sh`、CI workflow 不含 sqlc、goose、`migrations/`、`buf.gen.client.yaml`、`clients/packages/types`、`protoc-gen-openapi` 或组件默认栈；preset 只选择组件，不重复定义 compose/env/DSN/生成/客户端契约事实。
- 组件生成与迁移钩子：`sqlc` gen 钩子对含 `sqlc.yaml` 的应用运行 `go tool sqlc generate`；`client-contract` 写入客户端契约文件/工具并注册到多个 interface 应用；`migrate` 仅对适用钩子（`migrations/`）的应用执行，无应用时跳过。
- 规则包：组件目录 `rule_packs` 合法性、激活集合（组件映射 + interface 层 + preset extra_packs）与规范顺序、孤儿包/路由一致性、规则 ID 前缀与唯一性、策略占位符替换与缺失报错、AGENTS 静态核心路由不含包名/标记、规则索引任务→包路由只含激活包与无包空态、大小预算。
- 文档渲染：模板渲染确定性与排序、无时间戳/版本、所有权头、Mermaid 节点/边/转义/未知注释规则、TODO 标记、配置段推导、ADR 索引、跳过已存在/`--force`/stale 包处理、`docs render --preset` opt-in 写元数据与回滚、`docs check --adr`（frontmatter 校验、缺 frontmatter 跳过、重复 id、id/文件名不一致、supersedes 悬空/自引用、未知字段、目录缺失）、消费者文件不触碰。
- skill 安装：global/workspace 目标路径、`--agent` 映射、manifest 清单、幂等重装、仅更新清单文件、未知文件冲突与 `--force`、dry-run/json、不修改元数据与文档。
- 最终验收一致性：生成项目（内建 layout + default/partial preset）的核心路由（AGENTS 静态核心规则与规则索引指针，规则索引仅当前激活包 + 任务→包表，无未激活包）、GLOSSARY 术语、架构图/ADR 链接/TODO 标记与生成物 absence；kit 文档相对链接可解析、`docs/spec/*.md` 全部列入 `docs/agents/domain.md`、`docs/REQUIREMENTS.md` 命令语法中的命令与 flag 均存在于根命令树、受管输出与规则包文档齐全、迁移指南存在并被链接、无 ticket 编号中间说明残留。
- 旧项目兼容：外部 `--layout` + 旧 `schema = 1` 无 preset 元数据项目走旧流程；`app new` 与 `docs check --adr` 不改文档；`docs render` 无 preset 报 `invalid_preset` 且零写入；显式 `docs render --preset` opt-in 写元数据并保留消费者文档，默认跳过已有受管文件、`--force` 才刷新；冲突 preset 零写入；已完成的 preset 项目 `--resume` 为无操作。

## golden 测试

- `project new` 项目骨架（内建 layout 默认、外部 layout 覆盖、排除、改写、`tools/kratos-kit/templates/**` 不复制、layout 元数据不复制、`kratos-kit.toml`）。
- `project new --preset`：`default` + 示例 blueprint（多应用、依赖、前端、组件、外部系统、数据所有权、ADR 引用）产出完整具体项目；`minimal` 产出仅骨架与核心规则；无 preset 骨架产出核心文档且无规则包；`--dry-run` 无写入；预置 `blueprint.toml`/`docs/adr/*.md` 保留；`--resume` 续跑。
- `app new` service/admin/interface 核心树（含 Dockerfile、Compose、最小 `data.go`、conf 标记；admin 复用 service 模板，仅路径与层名不同）。
- `project init`（含已有 preset 字段保留与无 preset 旧项目）。
- `app component add` v1 组件（含 logging / tracing / auth 的层过滤与中间件顺序、`rule_packs` 激活）。
- `app list` 表格与 JSON。
- `gen data`（fixture `models.go` + 约定）。
- `gen proto`（标准 CRUD proto、按 service 判定存在性、create-only）。
- `gen api`（有/无注解、keyset、update_mask）。
- `docs render`（创建/跳过已存在/`--force`/stale 包、opt-in preset、JSON 计划）；`docs check --adr` 成功/失败/跳过自由格式文档。
- `preset list/show`、`blueprint validate/plan` 人类与 JSON 输出；`skills install` 文件树与 manifest。

### 生成文档与树的 absence 断言

golden 清单在比较完整内容之外，必须对渲染后的项目树与文档断言不存在生产输入泄漏：

- 不包含 preset 源文件/preset 目录/规则包源模板/组件模板。
- 不包含模板槽位标记（如 `kratos-kit:` 槽位、规则包插入点）或条件规则原文（“若安装……”“尚未生成的部分……”、模板/kit 分工段落）。
- 不包含未激活规则包的文件名、标题、规则 ID 前缀，或 `AGENTS.md`/规则索引中的引用；`AGENTS.md` 不出现规则包名与插入标记。
- 不包含时间戳、kit 版本、git commit 或随机值导致的不稳定内容。
- `app new` / `app component add` / `gen *` 执行前后 `docs/`（含消费者自定义文档）逐字节不变。

### 内建 layout 快照与规则文档

- 内建 layout 快照与 `layout/` 一致性测试：快照过期时提示运行 `go generate ./internal/layout`。
- 清理后的 layout 不包含 preset、能力规则包源、默认拓扑/条件规则/生产视角内容；核心规则与规则包满足前缀/预算测试；组件映射完整且无孤儿包。

## 集成测试

- 生成到临时目录，`go build ./...`（或 `go vet`），二次执行幂等，`--check` 通过/漂移失败，`--dry-run` 不写。
- 模拟 buf/wire 失败验证回滚；验证 stale `conf.pb.go` 能被 `--check` 发现。
- `app new` 后在生成项目里执行 `go build ./...`；`make gen && make build` 作为 layout 侧验收。
- preset/blueprint 编排：蓝图校验失败在任何写入前失败；编排步骤中途失败（模拟组件安装/buf/wire 失败）后已完成步骤与元数据一致、失败步骤回滚、`--resume` 续跑剩余步骤；`docs render` 不覆盖消费者文档、`--force` 才覆盖。
- 消费者自写文档（如 `docs/spec/data-model.md`）存在时，`app list --check` 与 `gen *`/`component add` 不受影响；`docs check --adr` 只检查带 frontmatter 的 ADR 并跳过自由格式文档与 `_template.md`。
- 元数据兼容：无 preset 的旧 `schema = 1` 项目所有既有命令通过；preset 来源 round-trip；`project new --preset --blueprint` 的 preset 来源写入元数据且外部源文件未进入项目。
- 真实端到端验收（不伪造工具）：使用真实内建 layout + default preset + 多应用蓝图（service/admin/interface、依赖、postgres/sqlc/rocketmq/redis/grpc-client/client-contract、前端、外部系统、数据所有权、ADR 引用）生成项目，按约定流程执行 `go mod download`、`go build ./...`、`go vet ./...`、`go test ./...` / `make build` / `make test`、`app list --check --json`、`docs check --adr --json`、`docs render --dry-run --json` 与 `--force` 确定性、`skills install --scope workspace --dry-run --json`；`make gen`/`make lint` 在工具链/客户端依赖可用时执行并如实记录环境限制。
- skill 安装：global/workspace 安装写 kit 资产、重装只更新清单内文件、不触碰项目文档与元数据。
- 单一最高测试接缝：复用根命令执行接缝（`executeWith`，注入 fake ToolRunner/Catalog）在临时目录驱动各命令；不新增 preset/blueprint/docgen 包级测试接缝，行为通过命令输出与生成树断言。
- sqlc 依赖：单元测试用 fixture `models.go`；需要 sqlc 的集成测试在 sqlc 缺失时跳过。
- 本仓库用 `go build ./...` / `go test ./...`；不接 CI；提交前按仓库根 `CLAUDE.md` 的诊断（gofmt/vet/gopls/golangci-lint/race）执行。
- 消费者迁移说明维护在 `docs/migration.md`，与 `docs/spec/metadata.md`、`docs/spec/docs-render.md`、`docs/REQUIREMENTS.md` 与 `CLAUDE.md` 互相链接；行为变更时同步更新迁移步骤。