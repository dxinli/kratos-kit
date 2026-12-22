# 分轮访谈参考

本文件定义 init-project 的分轮问题、建议默认值来源与停止条件。访谈在 agent 对话层进行；`kratos-kit` CLI 始终非交互。每轮只向用户提出当前轮的问题，给出基于 kit 输出的建议默认值，并等待用户回答后再进入下一轮。

## 通用规则

- **先查再问**：访谈前运行 `kratos-kit preset list --json`、候选预设的 `kratos-kit preset show <ref> --json` 与 `kratos-kit app component list --json`；所有候选、默认端口、默认组件、组件依赖与层限制都来自这些输出。
- **建议而非决定**：每轮可以提供建议默认值（来自 preset profile / 组件目录 / 上轮答案），但必须明确标注并请用户确认；不得把未确认的建议写入 blueprint 或 ADR。
- **用户意图而非 TOML**：用业务语言提问（例如“这个应用负责什么、谁调用它”），再翻译成 blueprint 字段。
- **缺失或冲突即停止**：答案缺失、互相矛盾或与 kit 校验冲突时继续提问或停止，不猜测、不自行裁决。
- **可回退**：用户修改前面轮次的答案时，重新核验受影响的后续答案（端口冲突、依赖方向、组件层限制、策略 key）。

## 轮 1：目标与预设

1. **目标目录**是什么？是否为空、已有项目或预置了 `blueprint.toml` / `docs/adr/*.md`？
   - 建议默认：由用户在请求中指定的目录；未指定时先问，不要默认覆盖当前目录。
   - 检查现有内容；已有 `kratos-kit.toml` 或非允许内容时停止并询问。
2. **项目名**是什么（`^[a-z][a-z0-9-]*$`）？
   - 建议默认：若目标目录名合法可作为候选，但请用户确认。
3. **Go module 路径**是什么（合法 module path）？
   - 建议默认：无 kit 输出可推导时给出候选（如 `example.com/<name>`）并明确请用户确认；不得静默使用。
4. **preset** 选择哪个？
   - 候选与描述来自 `kratos-kit preset list --json`（内置 `default`、`minimal`）；外部 preset 请用户给出本地目录路径或 git URL，git URL 还可给出 ref。
   - 建议默认：若用户没有偏好，列出内置候选并推荐 `default`（说明其 profile 默认端口/组件/策略/规则包，来自 `preset show default --json`）；若用户要纯骨架，推荐 `minimal`（其 profile 组件的空列表与无 `extra_packs` 来自 `preset show minimal --json`）。
   - 外部 preset 先运行 `kratos-kit preset show <ref> --json` 验证并把解析结果（profiles、policies、packs、extends_chain）展示给用户；失败则停止并请用户修正。
   - 记录最终 preset 引用（与蓝图 `preset` 字段一致）；若使用 `--preset` 与蓝图同时给出，二者必须解析到同一来源。

## 轮 2：应用清单与调用关系

对每个应用询问：

1. **应用名**（全局唯一，`^[a-z][a-z0-9-]*$`，与前端/外部系统共享名字空间）。
2. **layer**：`service` / `admin` / `interface`。解释三者职责（来自 AGENTS/规则；不替用户选择）。
3. **端口**：默认取所选 preset 对应层的 `profiles.<layer>.port`（来自 `preset show`；缺省 service/admin 9000、interface 8080）；所有应用端口必须全局唯一，用户指定的端口必须为 `1..65535`。
4. **职责**（`responsibility`）：用户描述的业务职责；未提供时说明文档将渲染固定 `TODO`，不要编造。
5. **调用关系**（`depends_on`）：只允许 `interface` 应用出站依赖 `service` / `admin` 应用；`service` / `admin` 的 `depends_on` 必须为空或 `[]`。
   - 若用户明确“没有出站依赖”，写 `depends_on = []`；若尚未确认，留缺省并说明文档会标记 `TODO: 调用关系未在 blueprint 声明`。
   - 目标必须存在、不能自依赖、不能成环；发现非法方向/环时立即指出并请用户修正。

有 preset 默认 `apps` 时可作为起点展示给用户，但蓝图一旦声明 `[[app]]` 就完全替换 preset 应用清单；任何声明的应用都要经过用户确认。

## 轮 3：组件、前端与外部系统

1. **每个应用的组件**：
   - 起点是所选 preset 对应层 profile 的 `components`（`kratos-kit preset show <ref> --json`）；用户可接受默认、增删或显式 `components = []`（表示不装任何组件）。
   - 可用组件必须来自 `kratos-kit app component list --json`：向用户展示 `name`、`layers`、`requires`、`generator`、`rule_packs`、`description`。
   - 只允许该应用层允许的组件；说明依赖闭包（例如 `requires` 声明的传递依赖由组件目录 DAG 解析，蓝图不重复写 `requires`）；依赖闭包有环或组件不存在时停止并请用户修正。
   - `sqlc` 等组件的依赖由组件目录自动展开，不要手工在 blueprint 中补非用户选择的传递组件（除非用户确认）。
2. **前端声明**（可选）：
   - `name`（与 app/external_system 全局唯一）、`framework`（如 react/vue/flutter，`^[a-z][a-z0-9-]*$`）、`kind`（`web` / `mobile` / `desktop`）、`depends_on`（只能引用 `interface` 应用；缺省表示未知，`[]` 表示无）、`responsibility`。
   - 明确告知用户：本阶段**不生成前端代码**，前端只进入文档、架构图与契约消费关系（例如 `<frontend> → <interface> → api/<interface>/v1/*.proto`）。
   - 建议默认：若用户没有前端需求，默认不声明任何 `[[frontend]]`；若用户要声明，框架与 kind 必须由用户给出或确认，不替用户假设。
3. **外部系统**（可选）：
   - `name`（全局唯一）、`kind`（`grpc` / `http` / `mq` / `database` / `other`）、`description`；应用可用 `external_deps` 引用已声明的外部系统名。
   - 建议默认：无外部系统；用户给出系统时补齐必填 `name` 与 `kind`，未知 `description` 留空并说明文档标记 TODO/未知。

## 轮 4：数据、策略与约束

1. **数据所有权**：
   - 顶层 `[[data_ownership]]`：`subject`（唯一非空字符串）、`owner`（必须引用已声明 app 名）、`description`（可选）；或应用级 `data_ownership = ["topic"]` 列表。
   - 建议默认：若用户未确认数据归属，留空并说明文档会渲染固定 `TODO: 数据所有权未在 blueprint 声明`；不要替用户分配数据主题或跨服务访问。
2. **策略覆盖**（可选）：
   - 只列出 `kratos-kit preset show <ref> --json` 中 `policies` 已有的 key 与当前默认值；覆盖写在顶层 `[policies]`（`app` 内不支持 `policies` 字段），类型必须与 preset 一致。
   - 建议默认：沿用 preset 默认值；不新增 preset 没有的 key，不改变类型；用户给出未知 key 或错误类型时停止并询问。
3. **约束与需要记录的决策**：
   - 询问是否有难以回退的决策（应用拆分/合并、层归属、服务边界与调用关系、数据所有权、技术选型、修改既有决策）；命中触发条件时按 `references/adr-triggers.md` 起草 ADR 并取得明确确认。
   - 记录尚未决定的开放项，作为交付报告中的 TODO/下一步，不要编造结论。

## 停止条件

遇到以下情况必须停止当前写入/生成流程并向用户提问或报告：

- 目标目录非法、已有 kratos-kit 项目或包含不允许的非空内容；已有 `blueprint.toml` / ADR 与当前输入冲突。
- 必需输入缺失：目标目录、项目名、Go module 路径、preset 选择、应用名/layer（或用户尚未确认关键默认值）。
- 用户答案与 kit 校验冲突：非法名称、重复名称、非法端口、端口冲突、未知组件、组件层不允许、组件依赖闭包有环、`depends_on` 方向非法/目标不存在/成环、`external_deps` 悬空、前端依赖非 interface 应用、`data_ownership.owner` 悬空、`data_ownership.subject` 重复、策略 key 不存在或类型不匹配、ADR 引用不存在或格式非法。
- preset 解析失败（不存在、非法、继承/模板问题）或 `preset show` / `blueprint validate` / `blueprint plan` 返回非零或 `ok: false`。
- ADR 草稿未获用户明确确认；用户拒绝写 ADR 或尚在修改。
- 任何 kit 命令失败、`ok: false` 或 dry-run 展示的计划/警告未获执行确认。
- 用户请求覆盖消费者已有的受管文档（如 `docs render --force`）但未明确确认覆盖。

停止时说明缺什么或冲突在哪里、已有哪些答案、下一步需要用户做什么；不要部分执行、静默修正或伪造成功。
