# 消费者迁移指南：旧模式 → preset / blueprint / docs render

本指南面向已使用 kratos-kit 的消费者项目，说明如何**按需、显式**启用 preset、blueprint、能力规则包与完成态文档渲染，同时不破坏旧项目。kit 不自动迁移、不改写已有元数据或文档；所有新能力都是追加式 opt-in。

## 1. 不强制迁移：旧项目原样可用

升级 kratos-kit 后，以下既有行为保持不变：

- **旧元数据**：`kratos-kit.toml` 仍为 `schema = 1`；没有 `preset` / `preset_ref` / `preset_commit` 字段的数据库照常解析与读写。`preset` 是可选字段，不会因升级被自动写入或改写。
- **旧命令**：`project init`、`app new`、`app list`、`app component list/add`、`gen data`、`gen proto`、`gen api` 的参数、校验、幂等、回滚与元数据形状不变。
- **新建项目的 legacy 流程**：不带 preset/blueprint 的 `project new` 保持原命令行参数与摘要输出；按最终文档规格（[docs-render.md](spec/docs-render.md) 初始创建模式），新创建的项目会写出完成态核心受管文档（无应用、关系为 TODO），替换骨架中的 layout 文档副本。这是早期“legacy 不渲染文档”设想的显式取代；它只影响之后新建的项目，已有旧项目仍默认不写 `docs/`。
- **外部 `--layout`**：`project new --layout <path|url>` 与 `project init --layout <path|url>` 继续工作；旧外部 layout 的骨架文件仍被复制和改写，核心文档/规则缺失时渲染回退到内建内容。
- **文档默认不动**：旧项目升级 kit 后，只有显式执行 `kratos-kit docs render` 才会写 `docs/`；`app new`、`app component add`、`gen data`、`gen proto`、`gen api` 永远不写、不重新渲染、不检查 `docs/`。
- **消费者自有文档**：自写的 `docs/**`（如 `docs/spec/data-model.md`）、自写 ADR 与自由格式文档不被 kit 读取、校验、覆盖或删除；`app list --check` 仍只检查元数据 ↔ 应用/组件结构。
- **`project init`**：不探测、不记录 preset；`project init --reconcile` 保留已有的 project 条目与可选 preset 字段。

因此，已有项目可以在完全不使用新流程的情况下继续开发与发布；不需要批量迁移，也没有必须修改的文件。

## 2. 现有项目如何 opt-in

对已有项目，推荐先预览再启用：

```bash
# 1) 查看可用 preset 与组件选项（只读）
kratos-kit preset list --json
kratos-kit preset show default --json
kratos-kit app component list --json

# 2) 预览显式启用 preset 后的文档计划（不写文件、不写元数据）
kratos-kit docs render --preset default --dry-run --json

# 3) 确认无误后显式启用并渲染
kratos-kit docs render --preset default --json
```

行为说明：

- **元数据没有 preset 且未给 `--preset`**：`docs render` 返回 `invalid_preset` 并提示 `project new --preset` / `docs render --preset <ref>`，不会猜测默认 preset，也不写任何文件。
- **显式 `--preset <name|path|url>`**：解析并校验预设；成功后把解析到的来源（内建名称、相对项目根的本地路径，或 git URL + `preset_ref` + `preset_commit`）写入 `kratos-kit.toml`；失败连同文档回滚，不写元数据。git URL 预设可用 `--preset-ref <ref>` 固定 ref。
- **元数据已有 preset**：省略 `--preset` 即使用元数据来源；若同时给出 `--preset`，必须解析到同一来源，冲突报 `invalid_preset`。
- **默认跳过已有文档**：`docs render` 默认只创建缺失的受管文件（例如新激活规则包对应的 `docs/agents/rules/packs/<pack>.md`），已有文件全部原样保留（`skip-existing`）。因此旧项目首次 opt-in 时，已有 `AGENTS.md`、规则与文档不会被重写；如果希望把已有的受管文档刷新为当前完成态，需要显式使用 `--force`。
- **`--force` 的边界**：只覆盖受管渲染输出（见 [docs/spec/docs-render.md](spec/docs-render.md)），并可删除带 kit 所有权头的已知 stale 规则包文件；消费者自定义文档、ADR 正文、蓝图与未知文件名永不触碰。覆盖前建议先 `--dry-run --force --json` 预览 `overwrite` 列表。
- **重复渲染确定性**：同一输入下重复 `docs render --force` 输出逐字节一致；没有时间戳、kit 版本或随机值。

渲染完成后可用以下检查确认迁移状态（均只读）：

```bash
kratos-kit app list --check --json
kratos-kit docs check --adr --json
kratos-kit docs render --dry-run --json
```

## 3. 新项目如何开始

新项目可以使用声明式全流程；所有命令非交互、支持 `--json`，写命令支持 `--dry-run`：

```bash
kratos-kit preset list --json
kratos-kit preset show default --json
kratos-kit app component list --json

# 编写消费者拥有的 ADR（docs/adr/<4 位数字>-<slug>.md）与 blueprint.toml 后：
kratos-kit blueprint validate blueprint.toml --adr-dir docs/adr --json
kratos-kit blueprint plan blueprint.toml --json

# 先 dry-run 确认计划，再执行
kratos-kit project new xianke --module example.com/xianke --name xianke \
  --preset default --blueprint blueprint.toml --dry-run --json
kratos-kit project new xianke --module example.com/xianke --name xianke \
  --preset default --blueprint blueprint.toml --json
```

- `project new --preset --blueprint` 按固定顺序编排既有原子能力：项目骨架 → 按层/名称创建应用（`app new`）→ 按组件目录 DAG 安装组件（`app component add`）→ 初始文档渲染。每一步复用原子命令的校验、快照、回滚与幂等，成功后才写该步元数据。
- **预置输入**：使用 preset/blueprint 时，目标目录允许预置 `blueprint.toml` 与 `docs/adr/*.md`；kit 只读取，不复制、不修改、不删除。
- **部分失败可续跑**：失败时已完成步骤与元数据保持一致；错误消息给出可执行 `--resume` 命令，使用相同输入加 `--resume` 继续（可先 `--resume --dry-run --json` 预览剩余步骤）。
- **不提供 preset/blueprint**：`project new` 仍走原有骨架流程，同样写出核心规则与完成态文档（无应用、关系为 TODO），元数据不写 preset 字段。
- **外部 preset**：`--preset <local-dir|git-url>`（git URL 可配 `--preset-ref`）；外部 preset 源文件不会进入项目，元数据只记录来源。

## 4. 在现有项目采用 blueprint

blueprint 是消费者拥有的可选声明文件，默认位于项目根 `blueprint.toml`：

- **可选**：没有 blueprint 时逐条命令流程（`app new` / `app component add` / `gen *`）仍有效；`docs render` 按元数据渲染实际应用/组件，缺失的职责、调用关系、前端、外部系统、数据所有权以固定 TODO 标记，不编造。
- **消费者拥有**：kit 只读取与校验蓝图，不生成、不修改、不复制、不删除；请自行放入项目根并纳入版本控制。
- **与元数据的关系**：元数据的应用/层/端口/已安装组件是结构事实权威；蓝图中的 app 必须已在元数据登记且 layer/port 一致，否则 `docs render` 报 `invalid_blueprint`（`metadata_mismatch`）。组件以元数据已安装记录为准，蓝图 `components` 只用于编排计划。
- **采用步骤**：在旧项目中直接编写 `blueprint.toml` 与 ADR，运行 `kratos-kit blueprint validate blueprint.toml --adr-dir docs/adr --json`；通过后运行 `kratos-kit docs render --dry-run --json` 预览，再以 `docs render --json` 写入缺失的受管文件，或用 `--force` 刷新已有受管文档。
- **ADR 引用**：蓝图应用/前端可用 `adrs = ["0001"]` 引用 `docs/adr/<4 位数字>-*.md`；正式 ADR 推荐带最小 frontmatter，`docs check --adr` 只检查带 frontmatter 的正式 ADR，自由格式文档跳过且不报错。

字段、校验与 TODO 语义详见 [blueprint.md](spec/blueprint.md) 与 [docs-render.md](spec/docs-render.md)。

## 5. 规则包激活与文档刷新

- **核心规则始终生效**：`docs/agents/rules/coding.md`、`engineering.md`、`adr.md` 总是渲染并出现在 `AGENTS.md` 路由中；`AGENTS.md` 保持纯静态，不列任何规则包名或插入标记。
- **能力规则包按需激活**：`service-data`、`messaging`、`interface-client`、`api-policies` 只在激活时写入 `docs/agents/rules/packs/<pack>.md`；`docs/agents/rules/README.md` 是规则索引，只列当前激活包（任务 → 规则包路由表），无激活包时输出固定空态文案：
  - 已安装组件映射：`postgres` / `sqlc` / `redis` → `service-data`；`rocketmq` → `messaging`；`grpc-client` → `interface-client`；
  - 存在任意 `interface` 应用 → `interface-client`；
  - preset 的 `extra_packs`（内建 `default` 声明 `api-policies`）。
- **激活变化只经显式渲染生效**：通过 `app component add` 安装/切换组件或启用不同 preset 后，kit 不会自动更新 `docs/`；只有显式 `docs render` 才会刷新规则包、规则索引与 `AGENTS.md` 路由。默认跳过已有文件；需要重写现有规则索引 / 规则文件时必须显式 `--force`。新激活但文件缺失的规则包会在默认模式下创建。
- **规则索引迁移**：旧版本把激活规则包直接写进 `AGENTS.md`；新版本把索引与任务路由放到 `docs/agents/rules/README.md`。旧项目中已有 `AGENTS.md` 与规则索引默认按 `skip-existing` 保留，确认预览后用 `docs render --force` 刷新为静态核心路由并重建规则索引。
- **策略值**：preset 的 `policies` 默认值可被蓝图 `[policies]` 覆盖，仅用于文档渲染与规则包取值（例如分页默认值/上限），不修改运行时配置文件，也不改变代码生成行为；引用缺失策略键时渲染在写盘前失败。
- **未激活包不出现**：未激活规则包的文件名、任务路由、规则 ID 与内容不会出现在消费者项目文档、`AGENTS.md` 或规则索引中；切换 preset/组件后残留的旧规则包文件默认仅作为 `stale` 警告保留，`--force` 只清理带 kit 所有权头的已知包文件。

规则与激活规则详见 [rule-packs.md](spec/rule-packs.md)、[docs-render.md](spec/docs-render.md)。

## 6. 文档所有权与无自动同步

- **创建后归消费者所有**：所有受管渲染输出首行带固定所有权注释头，创建后可自由编辑；kit 只在 `project new` 初始创建与显式 `docs render` 时写入。
- **无自动同步**：`app new`、`app component add`、`gen data`、`gen proto`、`gen api` 无论成功或失败都不写、不重新渲染、不检查 `docs/`；日常生成不会造成文档漂移或覆盖你的编辑。
- **默认不覆盖**：`docs render` 默认 `skip-existing`，只补缺失文件；`--force` 才覆盖受管输出。要刷新某一个既有受管文档之外的个性化内容，请将个性化内容放到消费者自有文档中。
- **消费者文档隔离**：`docs/spec/data-model.md` 等消费者文档不参与渲染、校验或 `app list --check`；`docs check --adr` 是独立、显式、只读的 ADR frontmatter 检查。

## 7. 前端：仅声明，不生成代码

本阶段不生成 React/Vue/Flutter 等前端项目骨架或代码：

- 在蓝图用 `[[frontend]]` 声明 `name`、`framework`、`kind`（`web` / `mobile` / `desktop`）、`depends_on`（只引用 `interface` 应用）、`responsibility` 与可选 `adrs`。
- 前端声明进入架构图、`docs/spec/architecture.md` 的前端章节、拓扑事实与契约消费关系（`<frontend> → <interface> → api/<interface>/v1/*.proto`）；未声明依赖时渲染固定 TODO 标记。
- `app new` 不处理前端，也不把前端放进 `app/*` 层；已有或后续手工创建的前端目录由消费者自行维护。共享 TS/OpenAPI 契约生成仍走既有 `buf.gen.client.yaml` / `make gen` 流程。

## 8. skill 与 agent 入口

- 安装随 kit 发布的 skill 资产：`kratos-kit skills install [--scope workspace|global] [--agent claude|agents|all] --json`（可加 `--dry-run`）；默认 `--scope workspace` 安装到项目根，`--scope global` 安装到 `$HOME`；安装只写清单拥有的 `.claude/` / `.agents/` 资产，不修改 `kratos-kit.toml`、`docs/` 或 `AGENTS.md`。
- 支持 skill 的宿主可用 `/init-project` 或自然语言触发完整流程：查询选项 → 分轮访谈 → 确认 ADR → 组装并校验蓝图 → dry-run 确认 → 执行生成 → 校验交付。
- 没有 skill 宿主的 agent 直接读取渲染后的 `AGENTS.md` 核心路由、规则索引 `docs/agents/rules/README.md` 与 `kratos-kit --help` / 各命令 `--json` 输出走同一流程；`kratos-kit project new --help`、`preset`、`blueprint`、`docs`、`skills` 命令的 `--help` 给出完整参数与示例。
- skill/agent 不直接写 `kratos-kit.toml`、应用目录、组件装配、生成代码或受管文档；所有结构写入都经 kit 命令。

## 9. 常见问题

- **`docs render` 报 `invalid_preset`（metadata has no preset）**：旧项目尚未 opt-in。加 `--preset <ref>` 显式启用，或保持旧模式不渲染。
- **首次 opt-in 后 `AGENTS.md` / 规则索引没变**：默认 `skip-existing` 保留已有文件，只会创建缺失文件（如新规则包）。确认预览后用 `docs render --force` 刷新受管输出。
- **`docs render` 报 `invalid_blueprint`（`metadata_mismatch`）**：蓝图声明的 app 未登记或 layer/port 与 `kratos-kit.toml` 不一致。先修正蓝图，或确认应用确由 kit 注册（不要手改元数据）。
- **旧项目还能继续用 `--layout` 吗？** 可以。外部 layout、旧元数据与旧命令行为不变；新文档渲染是独立显式步骤。
- **`kratos-kit.toml` 需要手工改吗？** 不需要；kit 是唯一写入者。元数据只在对应命令成功后更新，失败回滚。

相关实现规格见 [preset.md](spec/preset.md)、[blueprint.md](spec/blueprint.md)、[rule-packs.md](spec/rule-packs.md)、[docs-render.md](spec/docs-render.md)、[skill-agent.md](spec/skill-agent.md)、[metadata.md](spec/metadata.md) 与 [project.md](spec/project.md)。