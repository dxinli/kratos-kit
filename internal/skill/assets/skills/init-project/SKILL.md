---
name: init-project
description: 初始化 Kratos kratos-kit 项目：查询 preset/组件选项、分轮访谈并给默认值、起草并确认 ADR、组装校验 blueprint、确认 dry-run 计划、非交互执行 project new 并校验交付。用于用户要求新建/初始化项目、搭建 Kratos 服务骨架、选择预设或蓝图，或触发 /init-project 时。
---

# init-project

这是一个薄编排 skill：把用户的意图整理成用户确认过的 ADR 与 blueprint，再通过 `kratos-kit` 的确定性、非交互命令生成项目。kit 命令是唯一的写入者；访谈发生在 agent 对话层，CLI 本身从不交互。

开始前先读取同目录的参考文件：

- `references/interview.md`：分轮问题、建议默认值与停止条件。
- `references/adr-triggers.md`：ADR 触发条件、frontmatter 格式与模板。
- `references/blueprint.md`：blueprint 字段、示例与缺省/TODO 语义。
- `references/commands.md`：命令与参数清单、JSON/错误恢复、无 skill 宿主时的回退流程。

## 硬性约束

- **只通过 kit 命令获取事实与写入**：`kratos-kit.toml`、应用目录、组件装配缝、`go.mod` / `mise.toml` 依赖条目、生成代码与受管渲染文档一律不由本 skill 手写或修补，必须调用对应 `kratos-kit` 命令。
- **不编造决策**：preset、项目名/module、应用拆分/层/端口、组件、依赖、前端、数据所有权、ADR 内容都以用户确认或 kit 输出为准。输入缺失、冲突、命令报错或不确定时停止并提问，不猜测、不静默丢弃错误、不伪造成功。
- **只读 kit 命令输出**：选项和默认值来自 `kratos-kit preset list --json`、`kratos-kit preset show <ref> --json`、`kratos-kit app component list --json` 等命令输出；不读取 kratos-kit 源码或凭记忆猜选项。
- **受管文件写入权限**：消费者拥有的 `blueprint.toml` 与 ADR 正文由本 skill 按用户确认后写入目标目录；ADR 写入前必须获得用户明确确认。受管渲染文档只在 `project new` 初始创建时由 kit 写入；后续只有用户明确要求才可运行 `kratos-kit docs render`。
- **禁止覆盖**：不得调用 `kratos-kit docs render --force` 覆盖消费者已编辑文档，除非用户明确要求并确认覆盖范围。
- **前端不生成代码**：蓝图中的 `[[frontend]]` 只用于文档、架构图与契约消费关系；本阶段不生成前端代码，不把前端塞进 `app/*`。
- **不绕过校验**：任何 kit 命令返回非零退出码或 `ok: false` 时，立即停止后续步骤并按 `references/commands.md` 展示错误码与恢复建议。

## 流程

按以下顺序执行，每一步完成并确认后再进入下一步。

### 1. 检查目标状态

确认目标目录（用户指定；未指定时先询问，不要默认覆盖当前目录）、是否已有 `kratos-kit.toml`、是否已有项目内容，以及是否预置了消费者拥有的 `blueprint.toml` 与 `docs/adr/*.md`。

- 目标路径不存在、为空目录或只含 `.git` 可以继续；使用 preset/blueprint 时，目标目录允许预置 `blueprint.toml` 与 `docs/adr/*.md`。
- 目标已是一个 kratos-kit 项目、包含其他非空内容或输入冲突时**停止并询问**用户；绝不自动清理、移动或覆盖已有文件。
- 记录预置的 blueprint/ADR，后续不覆盖它们；若已有 blueprint 或 ADR 与访谈结论冲突，停止并请用户决定。

### 2. 查询选项

在对话中运行并读取：

- `kratos-kit preset list --json`
- `kratos-kit preset show <候选> --json`（外部本地目录或 git URL 也可；git URL 可用 `--preset-ref <ref>`）
- `kratos-kit app component list --json`（无 `<app>` 的目录查询，不要求项目已存在）

把 kit 输出的候选项、profile 默认端口/组件、可选组件（含 `layers`、`requires`、`rule_packs`）、策略默认值与 `packs` 原样引用给用户；不要自行补充 kit 未声明的选项。

### 3. 分轮访谈

按 `references/interview.md` 进行四轮访谈；每轮给出基于 kit 输出的建议默认值，让用户回答意图而不是 TOML。缺失或冲突时继续提问，不编造：

1. 轮 1：目标目录、项目名、Go module 路径、preset 选择（内置名称、外部本地路径或 git URL）。
2. 轮 2：应用清单（name、layer、端口、职责）与调用关系（谁依赖谁）；默认端口与组件取自所选 preset 的对应 profile。
3. 轮 3：每个应用的组件选择（基于 profile 与组件目录选项，向用户说明依赖闭包与层限制）、前端声明（框架、kind、依赖的 interface 应用；不生成代码）、外部系统与依赖。
4. 轮 4：数据所有权、策略覆盖（只能覆盖 preset `policies` 中已有的 key）、约束与需要记录的决策。

### 4. ADR 起草与确认

按 `references/adr-triggers.md` 的触发条件识别难以回退的决策（应用拆分/合并、层归属、服务边界与调用关系、数据所有权、技术选型、修改既有决策）。为每个触发项起草 ADR（最小 frontmatter + 正文），向用户展示草稿并说明触发原因。

- 只有用户**明确确认**后才把 ADR 写入 `<target>/docs/adr/<NNNN>-<slug>.md`。
- 用户未确认、拒绝或要求修改时，不写入；先修改草稿并重新确认，或记录为未决问题。
- 已有 ADR 需要取代时使用新的编号，并在 `supersedes` 中引用原 ID；不改写历史 ADR。

### 5. 编写并校验 blueprint

根据已确认答案组装 `<target>/blueprint.toml`（消费者拥有的文件；字段与示例见 `references/blueprint.md`）。只引用已确认写入的 ADR ID，使用已确认的应用、层、端口、组件、依赖、前端、外部系统、数据所有权与策略覆盖。

写入后在继续前校验：

```text
kratos-kit blueprint validate <target>/blueprint.toml --adr-dir <target>/docs/adr --json
```

校验失败时根据 `errors[].path` / `code` / `message` 修正蓝图或向用户询问；循环直到通过，不静默丢弃错误。校验通过前不得进入 dry-run 或执行生成。

### 6. dry-run 计划与确认

依次运行只读计划命令：

```text
kratos-kit blueprint plan <target>/blueprint.toml --json
kratos-kit project new <target> --module <module> --name <name> --preset <preset> --blueprint <target>/blueprint.toml --dry-run --json
```

可选使用 `kratos-kit blueprint plan <target>/blueprint.toml --project <target> --json` 预览已有项目上下文的 satisfied/pending 状态。

向用户展示步骤（skeleton、app、components、docs）、应用/层/端口/组件、激活规则包、文档计划与全部 `warnings`；只有用户明确确认后才继续执行。dry-run 不得创建目标目录、元数据或任何文件。

### 7. 执行生成

调用非交互命令（不加 `--dry-run`，也不要自行加 `--resume`，除非前一次失败后按错误提示恢复）：

```text
kratos-kit project new <target> --module <module> --name <name> --preset <preset> --blueprint <target>/blueprint.toml --json
```

不要自行执行 `mkdir` 应用目录、修改 `go.mod`、写 `kratos-kit.toml` 或绕过组件安装；不要根据失败输出自行补齐生成物。失败时按步骤 9 处理。

### 8. 校验与交付

按顺序验证并汇报：

1. 运行 `kratos-kit app list --check --json`，确认元数据与项目结构/组件一致。
2. 若存在正式 ADR，运行 `kratos-kit docs check --adr --json --adr-dir <target>/docs/adr`（或在项目根运行 `kratos-kit docs check --adr --json`），确认 frontmatter。
3. 可选验证（如 `go build ./...`、`make gen`）必须先询问用户并在获得确认后执行；失败时按 `project.md` 的失败/恢复语义报告，不绕过。
4. 向用户汇报：生成的应用、激活规则包、文档位置、`TODO` 未决项与下一步显式命令（`kratos-kit gen data <app> --all`、`kratos-kit gen proto <app> --all`、`kratos-kit gen api <app> --all` 等）。

文档默认由初始创建写入；之后用户需要刷新文档时，只有用户明确要求才运行 `kratos-kit docs render --dry-run --json` 预览，再运行 `kratos-kit docs render --json`。默认跳过已存在文件；只有用户明确要求覆盖时才可使用 `--force`。

### 9. 失败处理

任何 kit 命令返回非零退出码或 `ok: false` 时：

- 立即停止后续写入与生成步骤，不覆盖、不清理、不伪造成功。
- 解析并展示稳定的错误码与消息（`error.code` / `error.message` / `error.details`；`kratos-kit blueprint validate` / `kratos-kit blueprint plan` 输出 `ok: false` 与 `errors[]`），给出可执行恢复建议。
- 多步执行失败时，已完成的步骤与元数据保持一致；按错误提示使用相同输入与 `--resume` 继续（可先用 `--resume --dry-run --json` 预览剩余步骤），不要删除目录重来。
- 若错误是输入缺失/冲突/需要用户决策，停下向用户提问，不自行猜测。
