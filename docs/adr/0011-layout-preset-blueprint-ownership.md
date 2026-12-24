# layout、preset、规则包与消费者文档的所有权拆分

## 背景

当前内建 layout 同时承担项目骨架、架构设计 spec 与编码/工程规则，并在 `project new` 时整份复制进消费者项目。结果是：

- layout 的文档携带生产侧视角、默认 PG/Redis/RocketMQ 拓扑与条件句；消费者拿到的是模板说明，不是自己的项目架构。
- 通用约束与默认技术组合派生的能力规则（sqlc/迁移、MQ/outbox、grpc-client、鉴权/幂等/分页等）混在同一份 rule 文件里；未安装 MQ 的项目也会读到 MQ 规则，换 preset 需要回改 layout 规则文档。
- 消费者应用拆分、依赖、前端与 ADR 没有结构化入口，文档与生成结果只能靠模型自由发挥，既无法校验也无法保证可重复。
- 文档一旦生成，layout 文档、生成文档与消费者自定义文档没有明确边界，生成命令和消费者编辑容易互相干扰。

## 决策

采用“生产输入、生成执行、消费者产物”三层分离的所有权契约：

1. **layout 只保留项目骨架与核心文档/核心规则**。layout 保留工程骨架文件（Makefile、脚本、buf、CI、工具配置、目录 README、dev compose 等）、核心设计文档（架构与项目管理）、核心规则（`coding.md` 核心、`engineering.md` 核心、`adr.md`）、ADR README/模板、通用 `GLOSSARY.md`，以及带激活规则包插入点的 `AGENTS.md` 核心路由。layout 不携带 preset、能力规则包源、组件专属规则、默认拓扑图、条件规则句或模板/kit 分工说明。
2. **preset 与能力规则包源在 kit 侧**。preset（内置或外部目录/仓库）声明推荐组合、按层默认组件与端口、策略默认值、额外规则包与文档模板引用；能力规则包（service-data、messaging、interface-client、api-policies）作为 kit 内嵌资产维护。新增或修改 preset、规则包不需要修改 layout 核心文档，也不进入消费者项目。
3. **blueprint 是消费者拥有的结构化声明**。消费者（人或 agent）编写并拥有 `blueprint.toml`，声明 preset 引用、应用清单（层、端口、组件、依赖、职责、ADR 引用）、前端、外部系统与数据所有权；kit 只读取与校验，不生成也不修改。没有 blueprint 时逐条命令流程仍然有效，结构事实仍来自 `kratos-kit.toml`。
4. **文档渲染产出完成态，不泄漏生产输入**。kit 在 `project new` 初始创建与显式 `docs render` 时，依据 preset、元数据、blueprint、组件目录与 ADR frontmatter 确定性渲染具体项目文档、生效规则与 Mermaid 架构图。消费者项目中不得出现 preset 源文件、规则包源/模板、槽位标记、条件规则原文、未激活规则包或“模板/kit 分工”叙述。
5. **生成文档创建后归消费者所有**。渲染生成的文档带固定所有权头；创建完成后消费者可自由编辑。`app new`、`component add`、`gen data`、`gen proto`、`gen api` 不写、不重新渲染、不校验 `docs/`；文档只由 `project new` 初始创建和显式 `docs render` 写入。`docs render` 默认跳过已存在文件，只有显式 `--force` 才覆盖。消费者自定义文档与 ADR 正文不在 kit 的读取、校验或覆盖范围内；只有显式 `docs check --adr` 检查带 frontmatter 的 ADR，缺少 frontmatter 的文件被跳过而非报错。
6. **元数据保持向后兼容**。`kratos-kit.toml` 仍由 kit 唯一写入，`schema = 1` 不升版；仅新增可选的 preset 来源字段（builtin 名称，或外部本地路径/git URL + ref + commit）。没有 preset 的旧项目读取与所有既有命令行为不变，不强制迁移；消费者通过 `project new --preset` 或显式 `docs render --preset` 选择启用。
7. **非交互命令与薄 skill 共用一套实现**。kit 提供 `preset list/show`、`blueprint validate/plan`、`project new --preset --blueprint --dry-run`、`docs render`、`docs check --adr`、`skills install` 等确定性命令（均支持 JSON，写命令支持 dry-run，绝不交互提示）。随 kit 发布的 `/init-project` skill 只做访谈、ADR/blueprint 起草与命令编排，不直接写元数据或生成结构；不支持 skill 的 agent 通过 CLI JSON 与 `AGENTS.md` 核心路由走同一流程。前端本阶段只在 blueprint 中声明并进入架构图与契约消费关系，不生成前端代码。

## Considered Options

- **继续把规则与文档放在 layout 并靠条件句共存**：实现简单，但消费者读到未安装能力的规则和模板视角，preset 无法独立演进，文档无法区分 layout 与项目自身；被否决。
- **把 preset 与规则包放进消费项目**：可离线查看来源，但生产输入会泄漏进消费者项目，且与“项目不携带、不覆盖模板/组件目录”的既有边界冲突；被否决。
- **让每次生成命令自动同步文档**：文档始终最新，但会覆盖或反复 churn 消费者编辑，失去文档所有权；被否决，改为显式 `docs render` 且默认不覆盖。
- **元数据升到 schema = 2**：表达更“干净”，但旧项目必须迁移或双读；与“升级 kit 不破坏既有项目、迁移显式 opt-in”冲突；改为 schema = 1 的可选字段。
- **由 agent 直接生成文档与元数据**：灵活但不可校验、不可重复，且 agent 可能绕过组件目录与装配缝；被否决，agent 只能调用 kit 命令并编写 blueprint/ADR 等消费者文件。

### 实现时细节的默认方向

#67 Further Notes 中留待实现决定的细节已在本 ADR 与规格中固定默认方向，实现与评审按此验收：

- **preset 字段**：`preset.toml` 顶层 `schema` / `name` / `description` / `extends` / `doc_template` / `extra_packs` / `profiles.{service,admin,interface}` / `policies` / `apps`；内置 `default`、`minimal`；详见 [preset.md](../spec/preset.md)。
- **blueprint 字段**：`blueprint.toml` 顶层 `schema` / `preset` / `preset_ref` / `[policies]` / `[[app]]` / `[[frontend]]` / `[[external_system]]` / `[[data_ownership]]`；详见 [blueprint.md](../spec/blueprint.md)。
- **元数据兼容**：不升 `schema`（保持 `1`）；`[project]` 可选 `preset`、`preset_ref`、`preset_commit`；无 preset 旧项目不迁移、不改行为。
- **skill 打包与安装位置**：kit 内嵌 `skills/init-project/` 与 `commands/init-project.md`；`skills install` 默认 `--scope workspace --agent all`：写入项目根的 `.claude/skills/init-project/` + `.claude/commands/init-project.md` 与 `.agents/skills/init-project/`；显式 `--scope global` 才安装到 `$HOME` 的对应目录；清单管理且只更新 kit 拥有的文件。
- **文档覆盖语义**：`docs render` 默认跳过已存在文件（不覆盖、不删除）；只有显式 `--force` 覆盖受管渲染输出，并可清理已知未激活包文件；`project new` 初始创建写完成态文档但保留预置蓝图/ADR。
- **规则大小预算**：`AGENTS.md` ≤ 12 KiB，核心 `coding.md` ≤ 12 KiB、`engineering.md` ≤ 8 KiB、`adr.md` ≤ 4 KiB，单包 ≤ 8 KiB，核心合计 ≤ 24 KiB，激活规则合计 ≤ 48 KiB；跨任务通用约束提升到核心。

## Consequences

- layout 文档与规则需要清理：移除默认拓扑图、条件数据/下游/鉴权/追踪描述、模板生产视角段落与组件专属术语；能力规则改写为激活后生效的规则包。
- 新增实现规格：`docs/spec/preset.md`、`blueprint.md`、`rule-packs.md`、`docs-render.md`、`skill-agent.md`；同步更新 `project.md`、`metadata.md`、`conventions.md`、`component.md`、`app.md`、`testing.md` 与 `docs/REQUIREMENTS.md`。
- 引入新命令与参数（preset、blueprint、docs、skills）；命令实现继续遵守既有命令树、JSON、dry-run、快照、回滚与幂等约束。
- 生成项目文档带所有权头；文档 golden 测试需要同时断言生产输入与未激活规则包不出现。
- 内建 layout 快照继续由 `go generate ./internal/layout` 维护；layout 清理后快照与测试同步更新。
- `docs check --adr` 是独立、显式、只读的检查，`app list --check` 范围不变。

**Status**: accepted (2026-12-22)。修订 ADR-0002 中“layout 文档整份进入消费者”的成员范围、ADR-0003 中元数据字段（新增可选 preset 来源，schema 仍为 1）与 ADR-0009 中内建 layout 的内容边界；ADR-0009 的嵌入方式与 ADR-0010 的 dev compose 仍有效。关联 ADR-0001、ADR-0003、ADR-0009。