# 核心规则与能力规则包实现规格

规则分为始终生效的**核心规则**与按项目能力激活的**能力规则包**。核心规则与核心文档源在 layout 侧维护；能力规则包源在 kit 侧内嵌资源中维护，不进入 `layout/`，也不随 `project new` 整份复制。消费者项目只包含当前激活的规则包；`AGENTS.md` 只路由核心规则并静态指向规则索引，规则索引只列当前激活的包。

## 核心规则

核心规则始终写入并加载，包含三个文件（位置与现有规则目录一致）：

| 文件 | 前缀 | 内容 |
| --- | --- | --- |
| `docs/agents/rules/coding.md` | `ARCH-`、`API-def/err/ver`、`CFG-`、`TEST-` | 架构结构与边界、依赖方向（通用分层方向，含 interface 的 data 方向）、分层职责核心、命名、错误模型基础、API 定义/错误/版本兼容基础、配置、测试核心 |
| `docs/agents/rules/engineering.md` | `MAKE-`、`TOOL-`、`CI-`、`ENV-` | Makefile、工具链、CI 与质量门禁、环境文件；协作约定（原 `COLLAB-*`）作为项目模板默认写入并可由消费者调整 |
| `docs/agents/rules/adr.md` | `ADR-` | ADR 触发条件、格式、状态与“何时必须写 ADR” |

核心规则只保留与具体组件、preset、应用层无关的通用约束；不出现条件句（“若安装 MQ……”“未生成的部分……”）。

### ADR 触发规则（`adr.md`）

必须写 ADR 的决策（可判定，agent/评审据此判断）：

- 应用拆分或合并（新增/合并 `app/*/*` 边界）。
- 应用层选择（service / admin / interface 的归属变更）。
- 服务边界与调用关系（新增跨应用依赖、`depends_on` 变化）。
- 数据所有权变更（数据主题归属、跨服务数据访问）。
- 技术选型（框架、存储、消息、协议、外部依赖引入/替换）。
- 修改或取代既有已接受决策（必须引用 `supersedes`）。

规则前缀 `ADR-trigger-01`、`ADR-format-01`、`ADR-status-01` 稳定，编号不复用。

## 能力规则包

初始四个包，源位于 kit 内嵌资源 `internal/rulepack/packs/<pack>.md`，不含生产侧模板标记：

| 包名 | 规则前缀 | 内容（激活时生效） | 激活来源 |
| --- | --- | --- | --- |
| `service-data` | `DATA-` | postgres/sqlc 使用、migrations（goose 单文件）、`gen data`、事务与 `Tx`、仓储形态、PG 集成测试、数据层错误与适配 |
| `messaging` | `MQ-` | rocketmq 组件、消息信封、PG outbox 与至少一次投递、生产者/消费者生命周期与启动契约、订阅桩、重试与幂等 |
| `interface-client` | `IFACE-` | BFF 职责、grpc-client 壳与强类型下游适配器、每适配器独占连接、OpenAPI/TS 生成、下游错误透传与传输失败 |
| `api-policies` | `POLICY-` | 鉴权与请求头（`POLICY-auth-*`）、幂等与重试（`POLICY-idem-*`）、分页/过滤/导出/上传（`POLICY-page-*`）、限流与服务间调用（`POLICY-lim-*`、`POLICY-in-*`）、开放接口（`POLICY-open-*`）、回调（`POLICY-cb-*`）、技术栈边界（`POLICY-stack-*`） |

规则包内容要求：

- 包内条目写成“激活即适用”的断言，不写“如果安装了 X”之类的条件句；不重复核心规则（共享约束提升到 core，不在多个包复制）。
- 条目编号稳定且带固定前缀：核心沿用上表前缀；包使用 `DATA-`、`MQ-`、`IFACE-`、`POLICY-`（含子域段如 `DATA-sqlc-01`、`POLICY-idem-01`），编号只增不改、不复用。
- 包可引用 preset 提供的策略默认值，模板占位符形式 `{{policy:"<key>"}}`；渲染时替换为解析后的策略值（preset 默认 + 蓝图覆盖）。引用未提供 key 时渲染失败，不输出占位符。数值/业务策略默认值只在 preset `policies` 或蓝图覆盖中维护，不写死在包正文里。
- 包中不出现 layout、preset 源路径、模板槽位标记或“模板与 kit 分工”说明。
- 旧编码/工程规则中属于能力包的内容迁移时按语义分配到对应包；新增/修改规则时按下述默认方向选位置：所有任务或 ≥2 个包共同需要的约束放核心规则；仅某能力相关放对应包；跨包出现的重复先提升到核心。

## 激活规则

激活集合 = 核心规则 + 激活的能力规则包，按规范顺序 `service-data`、`messaging`、`interface-client`、`api-policies` 输出。能力包的激活条件取并集：

1. **组件映射**（权威在组件目录 `component.toml` 的 `rule_packs = [...]`，可空）：
   - `postgres`、`sqlc`、`redis` → `service-data`
   - `rocketmq` → `messaging`
   - `grpc-client`、`client-contract` → `interface-client`
   - `logging`、`tracing`、`auth` → 无（空列表）
2. **应用层映射**：存在任意 `interface` 层应用 → 激活 `interface-client`。
3. **preset 显式声明**：解析后的 preset `extra_packs` 中的包（如 `default` 的 `api-policies`）。

激活来源取“元数据中已安装组件 + 元数据中应用层 + 当前解析 preset 的 `extra_packs`”；不读取蓝图中的未生成组件声明作为已安装事实。`project new --dry-run` / `blueprint plan` 可用计划后的组件与层计算计划激活集合，与最终一致。

组件目录的 `component.toml` 增加可选字段 `rule_packs`（字符串列表，默认 `[]`）；组件目录加载时校验包名属于已知包集合、无重复。`blueprint validate` 与组件目录测试都使用同一映射函数。

## 规则路由与任务 → 包映射

核心 `AGENTS.md` 源在 layout 中，是纯静态文件，**不含任何插入标记**。最终项目中的 `AGENTS.md` 由 `project new` / `docs render` 写入：

- 只列出三个核心规则路径，并静态指向规则索引 `docs/agents/rules/README.md`；不出现能力规则包名、包路径或动态行。
- 保留“约束按任务读”的结构，并给出核心任务 → 规则的路由表：

| 任务 | 读取 |
| --- | --- |
| 应用/组件/协议/配置/测试/错误模型/命名/依赖方向 | 核心 `coding.md` |
| 构建/工具链/CI/环境/协作 | 核心 `engineering.md` |
| 决策记录、ADR 触发与格式 | 核心 `adr.md` |

规则索引 `docs/agents/rules/README.md` 由 kit 根据当前激活集合生成，始终存在于受管输出中：

- 声明本目录核心规则始终生效并链接 `AGENTS.md`；不复制核心规则路由表。
- 生成“生效的能力规则包”表，列为任务、规则包名、包文件相对链接（`packs/<pack>.md`）；只输出当前激活包，按规范顺序排序。
- 当前没有激活包时输出固定文案 `当前没有激活的能力规则包。`，不输出空表。
- 不出现未激活包名、空路径、模板标记或 preset 来源。

任务 → 能力规则包的路由映射（规则索引中只输出激活包对应的行）：

| 任务 | 规则包 |
| --- | --- |
| 数据层、表、迁移、sqlc、事务、PG 集成测试 | `service-data` |
| RocketMQ、outbox、事件与消费者 | `messaging` |
| BFF、下游客户端、OpenAPI/TS 契约 | `interface-client` |
| 鉴权、幂等、分页、导出、上传、限流、开放接口、回调 | `api-policies` |

## 文档与一致性测试

- `docs/agents/rules/` 下只存在三个核心文件、`README.md` 与 `packs/<active>.md`；未激活包不写入、不被 `AGENTS.md` 或规则索引引用；`AGENTS.md` 不出现任何包名、包路径或插入标记。
- 测试校验：每个组件的 `rule_packs` 值属于已知包集合；每个包有至少一个组件/层/预设触发路径且无孤儿包；激活函数的结果与规则索引/规则文件生成结果一致（无缺失引用、无未激活包名、无激活包被漏列）；核心规则与包内规则 ID 符合前缀且同文件内唯一。
- 消费者文档 golden 与渲染测试断言 absence：未激活包名/内容、AGENTS 中的包名与槽位标记、preset 源、模板槽位、条件规则句、生产视角段落不得出现。

## 大小预算（默认方向）

以 UTF-8 字节数计，由测试检查渲染源与生成结果：

| 对象 | 预算 |
| --- | --- |
| `AGENTS.md` | ≤ 12 KiB |
| 规则索引 `docs/agents/rules/README.md` | ≤ 4 KiB |
| 核心 `coding.md` | ≤ 12 KiB |
| 核心 `engineering.md` | ≤ 8 KiB |
| 核心 `adr.md` | ≤ 4 KiB |
| 单个能力规则包文件 | ≤ 8 KiB |
| 核心规则合计（三个文件） | ≤ 24 KiB |
| 当前激活规则合计（核心 + 所有激活包） | ≤ 48 KiB |

超过预算时先删除重复内容或把跨任务通用约束提升/归纳到核心；不得通过压扁格式规避。预算调整需改动本 spec 与对应测试。

## 实现细节

- 能力规则包源位于 `internal/rulepack/packs/<pack>.md` 并通过 `//go:embed` 内嵌；`rulepack.Read(name)` 返回原始包源，`rulepack.Render(name, policies)` 替换 `{{policy:"<key>"}}` 并在缺少 key 或存在非法占位符时报错（不输出占位符）；`rulepack.Meta/AllMeta` 提供包前缀与规则索引任务路由文本，`All/Sort/Derive` 保持规范顺序与校验。存储包正文只允许 `{{policy:"<key>"}}` 形式的占位符。
- 核心规则源为 `layout/docs/agents/rules/{coding,engineering,adr}.md`；渲染直接读取 layout 源（缺失时回退内建 layout）并加所有权头，不再按规则前缀或已安装组件过滤。核心规则保留原前缀（`ARCH-`、`API-def/err/ver`、`CFG-`、`TEST-`、`MAKE-`、`TOOL-`、`CI-`、`ENV-`、`COLLAB-`、`ADR-`）；迁移到能力包的规则使用 `DATA-`、`MQ-`、`IFACE-`、`POLICY-` 前缀。
- `layout/AGENTS.md` 与内置模板为纯静态核心路由源，不含插入标记；`docs.Render` 读取 layout 源，若源缺失、含旧 `kratos-kit` 规则包插入标记或缺少 `docs/agents/rules/README.md` 静态指针，则回退内置静态模板。`docs/agents/rules/README.md` 由 kit 模板生成（不来自 layout），始终列入受管输出并加所有权头；无激活包时输出固定空态文案。
- `internal/docs.ManagedPaths(packs)` 始终输出固定基础受管文件（含 `docs/agents/rules/README.md`）与每个激活包的 `docs/agents/rules/packs/<pack>.md`；`blueprint plan`、`project new` 的 docs 计划与 `--resume` 判定、`docs render` 渲染与 stale 扫描共用同一激活包集合。`docs render` 为激活包与规则索引写带所有权头的完成态文件，默认 `skip-existing`，`--force` 覆盖；策略值取解析后 preset 默认值叠加 blueprint `[policies]` 覆盖，缺 key 返回 `render_failed` 且在任何写入前失败。
- `app component list`（无 `<app>`）的人类表格与 JSON 均包含 `rule_packs`（空列表为 `[]`），且不要求项目元数据或项目目录。
- 测试覆盖：组件 `rule_packs` 合法性与映射完整性、无孤儿包、规则 ID 前缀/唯一性、策略占位符替换/覆盖/缺失报错、核心与包源及渲染结果的大小预算、AGENTS 静态核心路由与规则索引路由一致性（激活包文件存在、无未激活包引用、无包名进入 AGENTS）与渲染 absence 断言。
