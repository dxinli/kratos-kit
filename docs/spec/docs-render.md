# 文档渲染与所有权实现规格

文档渲染把生产输入（layout 核心文档/规则、preset、蓝图、组件目录、ADR frontmatter）与项目事实（元数据、已生成应用/组件）合成为完成态消费者文档。kit 只在**初始项目创建**（`project new`）与显式 `docs render` 时写文档；`app new`、`app component add`、`gen data`、`gen proto`、`gen api` 不写、不重新渲染、不校验 `docs/`。文档创建后归消费者所有。

## 渲染输出

受管渲染输出（kit 在初始创建/显式 `docs render` 时写入的路径集合）：

| 路径 | 内容 |
| --- | --- |
| `docs/spec/architecture.md` | 具体项目架构：实际应用、层、端口、组件、职责、依赖、前端、外部系统、数据所有权、实际配置段、Mermaid 架构图、ADR 链接、生效规则包 |
| `docs/spec/project-management.md` | 具体项目研发/环境/工具/命令与生成物说明（基于通用基线与实际应用清单） |
| `README.md` | 项目快速开始与实际应用入口 |
| `AGENTS.md` | 核心规则静态路由 + 指向规则索引 `docs/agents/rules/README.md`（见 [rule-packs.md](rule-packs.md)） |
| `docs/agents/rules/README.md` | 规则索引：当前激活能力规则包索引与任务→包路由 |
| `docs/agents/rules/coding.md`、`docs/agents/rules/engineering.md`、`docs/agents/rules/adr.md` | 核心规则 |
| `docs/agents/rules/packs/<pack>.md` | 仅当前激活的能力规则包 |
| `docs/adr/README.md`、`docs/adr/_template.md` | ADR 说明与最小模板（不被 `docs check --adr` 当作正式 ADR） |
| `GLOSSARY.md`、`docs/spec/README.md`、`CLAUDE.md` | 核心术语/规格说明/agent 入口 |

- 渲染输出**不包含**：preset 文件/源路径/继承链、规则包源/模板、组件模板、`kratos-kit:` 槽位标记、条件规则原文、未激活规则包、layout/kit 生产视角叙述（“尚未生成的部分……” “模板与 kratos-kit 的分工”）、时间戳、随机值、kit 版本或 git commit。文档中不出现具体 preset 名称/来源（如 `default` / 路径 / git URL；来源只记录在元数据），通用文档术语与命令语法中的 `preset` 字样属于正常说明。
- 所有渲染输出的 `docs/spec/architecture.md` 等由 kit 模板生成完成态；布局自带的通用核心文档作为 kit 侧源，不作为原始副本泄漏生产视角。
- 消费者自有的其他文档（如 `docs/spec/data-model.md`、自写 ADR、补充规格）不在输出集合，不读取、不校验、不覆盖、不删除。

### 所有权头

每个受管渲染输出文件在文件首行带固定 HTML 注释头（包括 `docs/adr/README.md` 与 `docs/adr/_template.md`；正式 ADR 不由 kit 渲染，消费者 ADR 的 frontmatter 必须保持首行）：

```markdown
<!-- kratos-kit 生成文档：创建后归项目所有，可自由编辑；仅显式 `kratos-kit docs render --force` 会重新渲染。 -->
```

该头无时间戳/版本；用于标识受管文档并支持 `--force` 语义。`kratos-kit.toml` 不是渲染输出，仍由元数据规则管理。

## 事实来源与缺省标记

渲染数据按确定性来源合成：

- **结构事实**（权威）：`kratos-kit.toml` 的 project 与 apps（name/layer/port/image/components）用于描述实际已生成项目；`go.mod` 提供 module 路径。
- **配置段**：从元数据已安装组件与组件目录声明推导（`server` 始终存在的传输段；数据组件对应 `data.<component>`；`grpc-client` 及下游应用对应 `clients.<downstream>` 等）；不扫描消费者自定义文档。
- **关系与意图**：蓝图提供 `depends_on`、`frontends`、`external_system`、`data_ownership`、`responsibility`、`adrs` 与 `[policies]` 覆盖；preset 提供 profile 缺省、策略默认值与预设应用的 `responsibility`/`depends_on` 声明；规则包按激活集合提供规则。无蓝图但 preset 声明了 `apps` 时，这些声明的职责与调用关系按声明渲染（省略的 `depends_on` 仍为未知 TODO，显式 `[]` 为已声明无依赖）；蓝图存在时以蓝图的（或蓝图未列 app 时经校验的 preset）有效应用清单为准。
- 缺失时显式标记 `TODO`，绝不编造内容。固定措辞：
  - 职责：`TODO: 职责未在 blueprint 声明`
  - 调用关系：`TODO: 调用关系未在 blueprint 声明`
  - 数据所有权：`TODO: 数据所有权未在 blueprint 声明`
  - ADR：`TODO: 未关联 ADR`
  - 前端依赖：`TODO: 前端依赖未在 blueprint 声明`
  - 蓝图未提供/无蓝图：未在 blueprint 或预设应用声明中给出的关系与职责按上述 TODO 标记，应用结构仍按元数据完整渲染。
- 蓝图提供的 app 必须已在元数据登记且 layer/port 一致，否则渲染前报错（不悄悄忽略或覆盖）；元数据中多出的 app 仍渲染并使用 TODO 补全信息。组件以元数据已安装记录为准，蓝图中的 `components` 只用于编排计划，不作为已安装事实。

## Mermaid 架构图

架构图由声明数据**确定性生成**，不由模型编写，规则固定：

```mermaid
flowchart LR
  subgraph frontends[前端]
    fe_staff_web["staff-web<br/>react / web"]
  end
  subgraph interfaces[接入层 interface]
    if_staff["staff<br/>:8080"]
  end
  subgraph services[领域服务 service / admin]
    svc_fulfillment["fulfillment<br/>service :9004"]
  end
  subgraph infra[数据组件与外部系统]
    comp_redis[("redis")]
    comp_postgres[("postgres")]
    ext_erp["erp<br/>http"]
  end
  fe_staff_web -->|"依赖"| if_staff
  if_staff -->|"依赖"| svc_fulfillment
  svc_fulfillment -.->|"组件"| comp_postgres
```

- 方向固定 `flowchart LR`；节点与边顺序固定：subgraph 顺序 `frontends` → `interfaces` → `services` → `infra`；节点按名称字典序；边按来源节点、目标节点字典序。
- 节点 ID 由固定前缀 + 名称规范化得到（小写字母数字，`-`/其他字符替换为 `_`，冲突时追加稳定后缀），标签中的引号/尖括号/反斜杠转义；空分组不输出。
- 节点集合：蓝图中声明的 frontend、元数据中的 app（按层分组）、app 已安装组件涉及的数据/客户端节点（postgres/redis/rocketmq 为共享组件节点）、蓝图声明的 external_system。
- 边只来自显式声明：`frontend.depends_on` → interface 应用；`app.depends_on` → 下游应用；app → 已安装数据组件（postgres/redis/rocketmq）与 `external_deps` → 外部系统。未声明或字段缺省时**不画边**，并在所有边之后以 Mermaid 注释行 `%% TODO: <对象> 调用关系未在 blueprint 声明` 标记（按对象名字典序；无蓝图/无声明时输出对应注释）；`depends_on = []` 表示已声明无依赖，不画边也不标 TODO，表格中写“无”。
- 前端依赖接口层的边标题按 `依赖`；应用依赖与应用—组件边使用固定标签；不推断、不补连未声明的调用关系。
- 渲染结果必须跨平台逐字节稳定（LF、末尾换行、无随机 map 顺序）。

## `docs render` 命令

```text
kratos-kit docs render [--blueprint <path>] [--preset <ref>] [--preset-ref <ref>]
                       [--force] [--dry-run] [--json]
```

- 项目定位：从 cwd 向上最近的 `kratos-kit.toml` 所在目录；元数据缺失报 `metadata_missing`。
- preset 解析：取元数据可选 preset 来源；若元数据没有 preset：
  - 未给 `--preset`：报错并提示用 `project new --preset` 创建或显式 `docs render --preset <ref>`（不猜测默认 preset）；
  - 给出 `--preset`：作为显式 opt-in 解析，校验通过并在渲染成功后把 preset 来源写入元数据（原子更新，失败回滚）。
  - 元数据已有 preset 且同时给出 `--preset`：必须解析为同一来源，不同则报错。
- blueprint：`--blueprint <path>` 显式指定；未给时若项目根存在 `blueprint.toml` 则读取，否则无蓝图（结构事实仍从元数据渲染，关系/职责为 TODO）。
- 写盘语义：
  - 默认**跳过已存在文件**，不覆盖、不修改，不删除任何文件；计划中标记 `skip-existing`。这适用于渲染输出中已有文件的消费者编辑。
  - `--force` 显式覆盖渲染输出中的已存在文件（`overwrite`）；仍不触碰非渲染输出文件、消费者自定义文档、ADR 正文。
  - 对 `docs/agents/rules/packs/` 下不再激活的包文件：默认不删除并报告 `stale` 警告；`--force` 仅删除带 kit 所有权头且属于已知包名的包文件，其他文件不删除。
  - 新文件标记 `create`。
  - `--dry-run`：完整校验与计算渲染结果，输出动作计划，不写文件、不改元数据（包括 preset opt-in 写入）。`--json` 输出计划而非文档内容。
- 原子性：渲染先在内存生成全部目标内容；写盘前快照受影响文件；写盘或元数据更新失败恢复快照与新建文件。
- 人类输出列出 `ACTION`（create/overwrite/skip-existing/stale）与路径、激活包、警告；`--json` 对象：

```json
{
  "ok": true,
  "project": {"dir": "/abs/path", "name": "xianke"},
  "preset": {"name": "default", "source": {"kind": "builtin", "value": "default"}},
  "packs": ["service-data", "messaging", "interface-client", "api-policies"],
  "blueprint": "blueprint.toml",
  "files": [
    {"path": "AGENTS.md", "action": "create"},
    {"path": "docs/spec/architecture.md", "action": "skip-existing"}
  ],
  "stale": [],
  "warnings": []
}
```

- `--dry-run --json` 的 `files` 动作中 `--force` 生效后的覆盖显示 `overwrite`；未给 `--force` 显示 `skip-existing`。失败输出统一错误对象（见 [skill-agent.md](skill-agent.md)），非零退出且无任何写入。

## ADR 格式与 `docs check --adr`

ADR 由消费者或 agent 编写，kit 不生成 ADR 正文（仅初始渲染 README 与 `_template.md`）。正式 ADR 文件命名 `docs/adr/<4 位数字>-<slug>.md`，正文为自由 Markdown；需要被 `docs check --adr` 识别时在首行加最小 YAML frontmatter：

```markdown
---
id: "0003"
title: "项目元数据与组件模型"
status: accepted
scope: ["metadata", "components"]
supersedes: []
---

正文……
```

字段规则：

- 必须字段：`id`（4 位数字字符串，与文件名前缀一致）、`title`（非空字符串）、`status`（`proposed` / `accepted` / `superseded` / `deprecated`）、`scope`（非空字符串数组，元素为非空标识）。
- 可选：`supersedes`（4 位数字 ID 数组；禁止自引用；每个被取代 ID 必须存在对应 ADR 文件）。未知字段报错；frontmatter 必须在文件第 1 行以 `---` 开始并有闭合 `---`，YAML 非法或字段错误报错。
- 没有 frontmatter 的文件（自由格式文档、README、`_template.md`、自定义 spec）**跳过，不报错**；文件名不符合 ADR 命名且带 frontmatter 的也不在检查范围内或被忽略。检查只读取 frontmatter，不校验正文。
- 多个 ADR 的 `id` 重复报错；`id` 与文件名前缀不一致报错。

命令：

```text
kratos-kit docs check --adr [--adr-dir <dir>] [--json]
```

- 显式、只读、opt-in；不要求 `--adr` 以外的检查（无 `--adr` 时报用法错误或帮助）。默认目录 `<项目根>/docs/adr`（项目根按 `kratos-kit.toml` 或当前目录；无 `--adr-dir` 且找不到项目元数据时报 `metadata_missing`；给出 `--adr-dir` 时不要求项目元数据）；目录不存在视为检查成功（0 个文件）。
- 成功人类输出摘要 `checked N, skipped M`；失败逐条列出文件、字段与原因并非零退出。`--json`：

```json
{
  "ok": true,
  "checked": 3,
  "skipped": 2,
  "errors": []
}
```

失败时 `ok: false`，`errors` 元素 `{"file":"docs/adr/0003-...md","field":"status","message":"..."}`。

## 与生成命令的隔离

- `app new`、`app component add`、`gen data`、`gen proto`、`gen api` 无论成功/失败都不写、不重新渲染、不检查 `docs/`；其 golden 与行为测试需断言调用前后 `docs/` 逐字节不变。
- `app list --check` 范围不变（只查元数据 ↔ 应用/组件文件系统结构），不检查文档；任何消费者自定义文档（如 `docs/spec/data-model.md`）不影响任何 kit 命令。
- 初始 `project new` 渲染：对全新生成的文件正常渲染；目标目录预置的消费者输入（`blueprint.toml`、`docs/adr/*.md`）不被覆盖，且其余渲染输出按初始创建写入（详见 [project.md](project.md)）。
- 重新渲染后消费者对受管文档的编辑会被 `--force` 覆盖；不使用 `--force` 时只补缺失文件，消费者控制权优先。
## 渲染细节

- **能力规则包输出**：`internal/rulepack` 内嵌 `packs/<pack>.md` 包内容并提供 `Read`/`Render`/`Meta`。`internal/docs.ManagedPaths(packs)` 输出固定基础受管文件（含 `docs/agents/rules/README.md`）与每个激活包的 `docs/agents/rules/packs/<pack>.md`（按路径排序）；`blueprint plan` / `project new` 的 `docs:render` 文件列表、`docs render --json` 的 `files` 与 `--resume` 的 satisfied 判定使用同一集合。激活包仍按元数据已安装组件/应用层与 preset `extra_packs` 推导，出现在 `docs render --json` 的 `packs` 与架构文档“生效规则包”的纯名称列表中。`AGENTS.md` 只路由三个核心规则文件并静态指向规则索引，不含槽位标记、包名、包路径或未激活包；`docs/agents/rules/README.md` 只列当前激活包的任务→包路由表，无激活包时输出固定空态文案。激活包渲染按 preset 默认值叠加 blueprint `[policies]` 覆盖替换 `{{policy:"<key>"}}`，缺 key 或非法占位符报 `render_failed` 且不写文件。残留已知包文件的 `stale` 扫描仍默认告警不删除，`--force` 只删除首行带所有权头的已知包文件，未知文件名永不触碰。
- **自定义 `doc_template` 数据模型**：`text/template`，`missingkey=error`，输出自动前置所有权头并规范为 LF、单个末尾换行。白名单字段**仅限**：`ProjectName`、`Module`、`Blueprint`（bool）、`Applications`（`Name`/`Layer`/`Port`/`Path`/`Transport`/`Components`/`Responsibility`/`DependsOn`/`DependsOnText`/`DataOwnership`/`DataOwnershipText`/`ADRs`/`ADRText`/`ConfigSections`）、`Frontends`（`Name`/`Framework`/`Kind`/`Responsibility`/`DependsOn`/`DependsOnText`/`ContractText`/`ADRs`/`ADRText`）、`ExternalSystems`（`Name`/`Kind`/`Description`）、`DataOwnership`（`Subject`/`Owner`/`Description`）、`ConfigSections`（`App`/`Sections`/`Text`）、`Components`（`Name`/`Category`/`Description`/`Apps`）、`Packs`、`Policies`（`Key`/`Value`）、`ADRReferences`（`ID`/`Title`/`Status`/`File`/`Link`）、`Topology`（`[]string`）、`ArchitectureDiagram`（Mermaid 图正文，不含围栏）。顶层模型不存在除上述列表外的其他字段或别名（如 `Name`、`Project`、`HasBlueprint`、`Apps`、`Externals`、`Ownership`、`ADRs` 或核心规则内容字段）；嵌套对象字段也仅限上述列出项。只提供安全函数 `join`、`codeList`、`cell`、`default`；不提供路径、环境变量、时间或任意代码执行；引用不存在的字段/键渲染失败（错误码 `invalid_doc_template`）。模型不包含 preset 名称、来源或模板路径。
- **核心文档与规则来源**：从项目 layout（内置或元数据记录的外部本地路径）读取 `GLOSSARY.md`、`docs/agents/rules/{coding,engineering,adr}.md`、`docs/adr/README.md` 与 `docs/adr/_template.md`，缺失时回退内置 layout；`AGENTS.md` 读取 layout 静态源，源缺失、含旧规则包插入标记或缺少 `docs/agents/rules/README.md` 静态指针时回退内置静态核心路由模板；`docs/agents/rules/README.md` 由 kit 模板按激活集合生成（不读取 layout 源）；其它受管输出由 kit 模板生成完成态内容。核心规则直接使用清理后的 layout 源，不再按前缀或已安装组件过滤。
- **`docs render` 错误码**：`metadata_missing`、`metadata_invalid`、`invalid_project`、`invalid_preset`、`preset_not_found`、`invalid_blueprint`、`blueprint_not_found`、`invalid_doc_template`、`render_failed`、`metadata_write_failed`、`invalid_input`。蓝图应用未在元数据登记或层/端口不一致在任何写入前报 `invalid_blueprint`，`details[].code = metadata_mismatch`。元数据没有 preset 且未给 `--preset` 报 `invalid_preset` 并提示 `project new --preset` 与 `docs render --preset`；显式 `--preset` opt-in 成功后才写元数据，失败连同文档回滚。
- **初始创建模式**：`project new`（含无 preset/blueprint 的 legacy 流程）在骨架/应用/组件后调用同一渲染器：无 preset/蓝图时输出核心规则、空态规则索引与空/ TODO 文档；骨架中的 layout 文档副本被完成态文档替换；目标预置的 `blueprint.toml`、`docs/adr/*.md` 与已存在受管文件按 `skip-existing` 保留；文档步骤先在内存完成全部渲染，写盘前快照受影响文档，失败回滚且不删除已完成的骨架/应用前缀。

## 架构图、ADR 关联与 ADR 检查细节

- **架构文档节结构**：`docs/spec/architecture.md` 共 §1–§12 节，依次为系统概览、架构图（Mermaid）、应用、前端、外部系统、数据所有权、拓扑事实、配置段、组件、生效规则包、决策记录与实现落点。前端章节（§4）表格包含名称、框架、类型、依赖接口应用、职责、ADR 与契约消费列（`<frontend> → <interface> → api/<interface>/v1/*.proto`，多依赖以 `; ` 分隔；已声明无依赖写“无”；未声明写 `TODO: 前端依赖未在 blueprint 声明`）。前端只进入文档/图/契约消费，不生成前端文件。
- **Mermaid 确定性规则**：
  - 内容固定以 `flowchart LR` 开头；subgraph 顺序固定 `frontends[前端]`、`interfaces[接入层 interface]`、`services[领域服务 service / admin]`、`infra[数据组件与外部系统]`，空分组整段省略；subgraph 内节点按对象名字典序排序。节点 ID 前缀：`fe_`（前端）、`if_`（interface 应用）、`svc_`（service/admin 应用）、`comp_`（数据组件）、`ext_`（外部系统）；名称规范化为小写 ASCII 字母数字、其他字符逐字符替换为 `_`（大写转小写）；同前缀内规范化冲突按名称排序后首个使用基础 ID，后续追加 `_2`、`_3`… 直到唯一。
  - 节点标签：前端 `<name><br/><framework> / <kind>`；interface 应用 `<name><br/>:<port>`；service/admin 应用 `<name><br/><layer> :<port>`；数据组件 `("<name>")`（cylinder 形状 `comp_x[("name")]`）；外部系统 `<name><br/><kind>`。用户数据先按 Mermaid 实体编码转义：`#` → `#35;`、`\` → `#92;`、`"` → `#quot;`、`<` → `#lt;`、`>` → `#gt;`，再插入 `<br/>`。
  - 数据组件节点是组件目录 `category = "data"` 的已安装组件（当前为 `postgres`、`redis`、`rocketmq`），跨应用共享同一节点。边仅来自显式声明，按来源节点 ID、目标节点 ID、标签字典序排序：`frontend.depends_on` → interface 应用（`-->|"依赖"|`）；`app.depends_on` → 下游应用（`-->|"依赖"|`）；应用 → 已安装数据组件（`-.->|"组件"|`）；`app.external_deps` → 外部系统（`-->|"依赖"|`）。目标节点不存在时不画不存在的边，不推断关系。
  - 未声明 `depends_on` 的应用/前端在所有边之后输出注释行 `%% TODO: <对象名> 调用关系未在 blueprint 声明`，按对象名字典序（应用无蓝图或蓝图未列出、字段缺省均视为未声明）；`depends_on = []` 已声明无依赖，不画边也不输出注释。无对应对象时（如无前端/无应用）不输出该对象的注释。
- **ADR 关联渲染**：渲染索引复用 `internal/adr` 的 frontmatter 解析；仅索引文件名符合 `docs/adr/<4 位数字>-<slug>.md` 且 frontmatter 字段合法的文件。应用/前端的 ADR 单元格按引用解析到目录中实际存在的文件，存在有效 frontmatter 时链接文本为 `ADR <id> <title> (<status>)`（无标题/状态时仅 `ADR <id>`），链接目标为从 `docs/spec/` 出发的相对路径 `../adr/<file>`；无 frontmatter 的自由格式文件仍按文件名链接（无标题/状态）。引用为空或全部无法解析时渲染固定 `TODO: 未关联 ADR`，绝不生成断链。渲染遇到非法 frontmatter 不失败，按无 frontmatter 处理（只按存在的文件链接）。“决策记录”表仅列被引用且已解析的 ADR 元数据，未解析引用不生成链接。
- **`docs check --adr` YAML 子集与校验语义**：仅支持 frontmatter 顶层标量、内联字符串数组 `[...]`、块列表（`- item`）、整行/行尾 `#` 注释、单/双引号标量与空数组；不支持嵌套 map/数组、多行标量、锚点/别名/标签；违反子集报 YAML 错误。标量按字符串读取（引号去除），`id` 与 `supersedes` 元素必须恰为 4 位 ASCII 数字；`scope` 元素匹配 `^[A-Za-z0-9][A-Za-z0-9._-]*$`；未知字段逐项报错；字段错误按 `file`/`field`/`message` 输出，结构/YAML 错误的 `field` 为 `frontmatter`。正式 ADR 文件 = 文件名匹配 `^[0-9]{4}-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`；`README.md`、`_template.md`、非正式命名 `.md` 与无 frontmatter 的正式文件计入 `skipped`，不检查也不报错；带 frontmatter 的正式文件计入 `checked`（含校验失败者）。`supersedes` 引用的 ID 只需目录中存在以该 4 位 ID 开头的正式 ADR 文件；重复 ID 在排序靠后的文件上报错。
- **`docs check --adr` 命令行为**：无 `--adr` 返回 `invalid_input`（`--json` 输出统一错误对象）并非零退出；默认目录为向上最近 `kratos-kit.toml` 项目根的 `docs/adr`，无元数据报 `metadata_missing`；显式 `--adr-dir` 不要求元数据；目录不存在成功且 `checked 0, skipped 0`；目录读取失败报 `invalid_input`。`--json` 校验失败使用检查结果对象 `{ok:false, checked, skipped, errors:[...]}`（非统一错误封装）并零写入；`errors[].file` 在默认项目根时为相对项目根的 `docs/adr/<name>`，显式 `--adr-dir` 时为该参数路径与文件名拼接。人类模式成功输出 `checked N, skipped M`；失败逐行列出文件、字段与原因（并返回非零）。检查只读，不写文件、元数据或文档。

消费者从旧项目显式启用 preset 与文档渲染的迁移方式见 [migration.md](../migration.md)。
