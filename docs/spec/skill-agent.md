# skill 与 agent 流程实现规格

kratos-kit 提供确定性、非交互、可脚本化的命令，人、agent 与 skill 共用同一套实现。skill 是薄编排层：只做访谈、ADR/blueprint 起草、调用 kit 命令与校验；**元数据、项目结构与生成物只由 kit 命令写入**，skill 不直接写 `kratos-kit.toml`、应用目录、组件装配、生成代码或受管渲染文档。消费者拥有的 `blueprint.toml` 与 ADR 正文由消费者/agent 编写（ADR 写入前需用户确认）。

## 安装与资产

kit 内嵌 skill 资产（源随 kit 版本发布，不在 `layout/`）：

```text
skills/init-project/
  SKILL.md                    # 触发描述、流程、停止条件
  references/interview.md     # 分轮访谈问题与默认提案
  references/adr-triggers.md  # ADR 触发条件与模板
  references/blueprint.md     # blueprint 字段与示例
  references/commands.md      # 命令、JSON、错误恢复清单
commands/init-project.md      # Claude Code 斜杠入口（薄转发到 skill）
```

```text
kratos-kit skills install [--scope global|workspace] [--agent claude|agents|all]
                          [--dir <workspace-root>] [--force] [--dry-run] [--json]
```

- `--scope` 默认 `workspace`（安装到项目根，避免侵入用户全局目录）；`workspace` 需要项目根（向上最近的 `kratos-kit.toml` 或 `go.mod`，或显式 `--dir`），无项目根报错；`global` 安装到 `$HOME`，可用在项目创建之前。
- `--agent` 默认 `all`，安装目标：
  - `claude`：`<root>/.claude/skills/init-project/` 与 `<root>/.claude/commands/init-project.md`。
  - `agents`（跨 agent 通用回退）：`<root>/.agents/skills/init-project/`（含 `SKILL.md` 与 references）。
  - `<root>`：global 为 `$HOME`；workspace 为项目根或 `--dir`。
- 安装目录内维护 kit 清单（如 `.kratos-kit-manifest.json`），记录 kit 拥有的相对路径与内容哈希；重装/升级只更新清单内文件并清理清单中已移除的旧文件，不触碰同目录其他用户文件。目标文件存在但不在清单中且非空时，报 `install_conflict` 并停止（询问后再用 `--force`），不覆盖消费者文件。
- 安装是幂等的；`--dry-run` 列出 `create`/`update`/`remove`/`unchanged` 动作与目标路径，不写文件。`--json` 输出 `{ok, scope, agent, roots, files:[{path, action}], manifest}`。
- 安装的 skill 是 kit 拥有的资产，不是消费者文档；`skills install` 不修改 `kratos-kit.toml`、`docs/` 或 `AGENTS.md`。不支持的 agent 通过下一节回退流程发现同一入口；已渲染项目的 `AGENTS.md` 核心路由包含指向 `kratos-kit --help`、JSON 命令与 `.agents/skills/init-project/SKILL.md`（存在时）的通用说明，并静态指向规则索引 `docs/agents/rules/README.md`，不依赖特定 agent 产品。

## Init-project 流程

`/init-project` 或自然语言触发时，skill 按以下顺序执行；每一步只调用 kit 命令获取事实，不读取 kit 源码或猜测选项：

1. **检查目标状态**：确认目标目录、是否已有 `kratos-kit.toml`/非空内容、是否有预置 `blueprint.toml`/`docs/adr/*.md`。目标目录不合法、已有项目或输入冲突时停止并询问，不自动清理/覆盖。
2. **查询选项**：`kratos-kit preset list --json`、`kratos-kit preset show <候选> --json`；需要组件选项/层/依赖时用 `kratos-kit app component list --json`（无 `<app>` 的目录查询不要求项目元数据，见 [component.md](component.md)）。所有候选项与默认值来自 kit 输出并原样向用户提出。
3. **分轮访谈**（每轮给出建议默认值，用户意图而非 TOML；缺失或冲突时继续提问，不编造）：
   - 轮 1：目标目录、项目名、Go module 路径、preset 选择（内置/外部路径/URL）。
   - 轮 2：应用清单（name、layer、端口、职责）与调用关系（谁依赖谁）；默认端口/组件取 preset profile。
   - 轮 3：每个应用的组件选择（基于 profile 与组件目录选项，说明依赖闭包与层限制）、前端声明（框架、kind、依赖接口层，不生成代码）、外部系统与依赖。
   - 轮 4：数据所有权、策略覆盖（仅 preset 已有 policy key）、约束与需要记录的决策。
4. **ADR 起草与确认**：按 `adr.md` 触发条件识别硬决策（应用拆分/合并、层归属、服务边界与调用、数据所有权、技术选型）；为每个触发项起草 ADR（frontmatter + 正文），向用户展示并获得明确确认后才把 ADR 写入目标项目 `docs/adr/<NNNN>-<slug>.md`。用户未确认不写，也不替用户做决定。
5. **编写 blueprint**：根据已确认答案组装 `blueprint.toml`（消费者拥有的文件，写入目标目录）；ADR 引用只使用已确认写入的 ADR ID。调用 `kratos-kit blueprint validate <path> --adr-dir <target>/docs/adr --json`；循环修正直到通过或向用户提问，不静默丢弃错误。
6. **dry-run 确认**：运行 `kratos-kit blueprint plan <path> --json` 与 `kratos-kit project new <target> --module <module> --name <name> --preset <ref> --blueprint <path> --dry-run --json`（目标可预置 `blueprint.toml` 与 `docs/adr/*.md`，见 [project.md](project.md)）。向用户展示步骤、应用/组件/文档/激活规则包与警告，获得执行确认后才继续。
7. **执行**：调用非交互的 `kratos-kit project new <target> --module <module> --name <name> --preset <ref> --blueprint <path> [--json]`（不加交互提示，不加 `--resume`，除非前一次失败后按错误提示恢复）。skill 不自行执行 `mkdir` 应用目录、修改 `go.mod`、写元数据或绕过组件安装。
8. **校验与交付**：运行 `kratos-kit app list --check --json`；可选提醒/执行 `go build ./...`、`make gen` 等由用户确认的验证（失败按 [project.md](project.md) 恢复语义报告）。运行 `kratos-kit docs check --adr --json`（若存在 ADR）确认 frontmatter。汇报生成的应用、激活规则包、文档位置、未决 TODO 与下一步（`gen data/proto/api` 等显式命令）。
9. **失败处理**：任何 kit 命令返回非零或 `ok: false` 时停止后续写入，按错误对象展示稳定错误码与恢复建议；多步失败按 [project.md](project.md) 的已完成前缀 + `--resume` 语义处理。禁止伪造成功或绕过校验。

## 非交互 CLI 与跨 agent 契约

- 所有新命令（`preset list/show`、`blueprint validate/plan`、`project new`、`docs render`、`docs check --adr`、`skills install`）默认非交互：无提示、无 TTY 检测、无颜色依赖（`--json`/非终端时纯文本），人类与 agent 调用同一路径。
- 稳定 JSON 输出：成功对象含 `ok: true`（或既有命令的既定形状附加契约），失败统一含 `ok: false` 与 `error`：

```json
{
  "ok": false,
  "error": {
    "code": "invalid_blueprint",
    "message": "blueprint 校验失败",
    "details": [{"path": "app[0].port", "code": "port_conflict", "message": "..."}]
  }
}
```

- JSON 输出到 stdout 为单个对象/数组，失败时也输出单个对象并以非零退出；诊断细节只写 stderr（人类 mode）。错误码稳定且可分支（不少于各 spec 列出的 code）；错误 message 包含可执行提示（如缺失元数据提示 `project init`、缺失组件提示确切 `app component add` 命令）。
- `--dry-run` 与 `--check` 只读且不写文件/元数据；写命令的 dry-run 输出完整计划与校验结果。所有新命令 `--help` 与 `Long`/`Example` 说明契约与示例；`--json` 对只读命令可用，对写命令与 `--dry-run` 组合可用。
- 跨 agent 回退：没有 skill 支持的 agent 读取 `AGENTS.md` 核心路由与规则索引即可发现流程入口，按 `preset list/show --json` → `blueprint validate/plan --json` → `project new --preset --blueprint --dry-run` → 执行 → `app list --check` → `docs render`（需要时）顺序调用；不依赖 Claude 专属格式。`skills install` 的 `.agents/skills` 安装与 CLI 输出提供同一份指南。

## 边界与禁止项

- skill/agent 不直接写 `kratos-kit.toml`、生成代码、组件装配、`go.mod`/`mise.toml` 依赖条目或受管渲染文档；这些必须经 kit 命令。
- skill/agent 不自行决定预设/端口/组件/依赖/ADR；缺输入或冲突时停止询问。
- skill 不调用 `docs render --force` 覆盖消费者已编辑文档，除非用户明确要求。
- 前端本阶段不生成代码；skill 只把声明写入 blueprint 并解释其进入文档/架构图。
- 不引入交互式 CLI wizard；skill 的访谈发生在 agent 对话层，CLI 始终非交互。

## 实现细节

- **资产嵌入与映射**：可安装资源位于 `internal/skill/assets/`，由 `internal/skill` 通过 `//go:embed all:assets/**` 内嵌；目录树与安装相对路径一致（`skills/init-project/SKILL.md`、`skills/init-project/references/{interview,adr-triggers,blueprint,commands}.md`、`commands/init-project.md`），不进入 `layout/`。`skill.Assets()` 返回按路径排序的资产列表，`skill.ReadAsset(rel)` 读取单个资产。`claude` 目标安装全部资产到 `<scopeRoot>/.claude/`；`agents` 回退目标只安装 `skills/` 子树到 `<scopeRoot>/.agents/`（不含 `commands/`）。`commands/init-project.md` 是薄转发（含 `$ARGUMENTS`，指向 `init-project` skill），不复制流程正文。
- **命令与参数**：命令组 `internal/command/skills`（默认 `RunE` 为 `cmd.Help()`，`NewCommand()` 无依赖）与叶包 `internal/command/skills/install`（恰好一个 `NewCommand()`），在根 `main.go` 注册；非交互。`--scope` 默认 `workspace`，`--agent` 默认 `all`；`--dir` 仅 `--scope workspace` 合法（与 global 组合报 `invalid_input`），显式 `--dir` 作为 workspace 根且必须是已存在目录（不要求目录内已有 `kratos-kit.toml`/`go.mod`）；未给 `--dir` 时从 cwd 向上查找最近的 `kratos-kit.toml` 或 `go.mod` 所在目录。global 根取 `os.UserHomeDir()`。
- **安装根与清单**：每个 agent 根目录（`<scopeRoot>/.claude` 或 `<scopeRoot>/.agents`）维护 `<agentRoot>/.kratos-kit-manifest.json`：`{"schema":1,"files":{"<install-relative path>":"sha256:<hex>"}}`。键为相对 agent 根的 slash 路径，必须位于 `skills/` 或 `commands/` 下；严格解析 JSON（未知字段、错误 schema、非法路径或哈希报 `manifest_invalid`），不写目标项目任何文件。清单中的文件视为 kit 拥有：重装比较内容，仅内容不同才 `update`；清单中已不在嵌入资产集的文件在重装时删除（文件存在则报 `remove`，缺失时仅清理清单）；同目录其他用户文件不触碰。目标路径已存在、不在清单且非空时报 `install_conflict`（目录冲突即使 `--force` 也不声明）；空文件可直接声明为 `update`；`--force` 声明并覆盖未拥有的普通文件；冲突在所有 agent 规划完成后统一失败，不产生任何写入。
- **原子性与写盘**：有实际变化时先对选中的 `.claude`/`.agents` 目录做快照，按 agent 顺序写文件（临时文件 + rename），再删除 stale 文件，最后写清单；任一写入失败恢复快照（包括删除本次新建文件/空目录并恢复旧文件与旧清单），报 `install_failed`。全部 `unchanged` 且清单字节一致时不写任何文件、不创建目录；`--dry-run` 只规划不创建目录/清单/文件。
- **JSON 语义**：成功对象为 `{"ok":true,"scope":"global|workspace","agent":"claude|agents|all","roots":[...],"files":[...],"manifest":[...]}`。`roots` 按 `claude` → `agents` 顺序（`--agent all` 两者，其他单个），元素 `{"agent":"...","root":"<agentRoot>","manifest":"<agentRoot>/.kratos-kit-manifest.json"}`，其中 `root` 是 agent 根目录而非 scope 根；`files` 每项 `{"agent":"...","path":".claude/...|.agents/...","action":"create|update|remove|unchanged"}`，`path` 相对 scope 根（正斜杠），每个 agent 内按路径排序，包含 `unchanged` 与 stale `remove`；`manifest` 按 roots 同序列出清单绝对路径。人类输出列出根、动作表、动作计数与清单路径；`--dry-run` 带 `Dry run: no files written.`。失败 `--json` 输出统一对象 `{"ok":false,"error":{"code":"...","message":"...","details":[{"path":"...","code":"...","message":"..."}]}}` 到 stdout 并非零退出（details 可省）；人类模式错误写 stderr。
- **稳定错误码**：`invalid_scope`、`invalid_agent`、`invalid_input`（参数组合/位置参数/无效 `--dir`）、`project_root_not_found`（workspace 无项目根，消息提示 `--scope global` 或 `--dir`）、`home_unavailable`（global 无法解析/访问 `$HOME`）、`manifest_invalid`、`install_conflict`、`install_failed`（I/O 或回滚失败）。
- **回退指南位置**：`skills/init-project/SKILL.md` 是主流程（步骤 1–9、确认门与禁止项、引用四个 references）；`references/commands.md` 含完整命令/参数清单、JSON/错误恢复与「跨 agent 回退指南」（与 SKILL 同序：`preset list/show --json` → `app component list --json` → 访谈/ADR 确认/blueprint → `blueprint validate --json` → `blueprint plan --json` 与 `project new --preset --blueprint --dry-run --json` → 执行 `project new --json` → `app list --check --json` / `docs check --adr --json` → 显式 `docs render`）。`layout/AGENTS.md` 与 `internal/docs/templates/agents.md.tmpl` 的常用命令节包含同一回退工作流、`.agents/skills/init-project/SKILL.md` 指针、`kratos-kit skills install`、`kratos-kit --help` 与 JSON 命令入口；布局快照与 golden 已同步，AGENTS 仍在 ≤12 KiB 预算内。
- **交付校验 JSON**：`app list --check --json` 输出稳定对象（见 [app.md](app.md)「`app list --check --json`」），供 skill 步骤 8 校验；`docs check --adr --json` 使用既有结果对象。测试通过根命令接缝覆盖 global/workspace、agent 映射、幂等/更新/清理/冲突/--force、dry-run、错误 JSON、回滚与项目文件不触碰；直接断言嵌入资产树与内容；解析根命令树校验资产引用的命令与 flag 均存在；断言渲染后的 `AGENTS.md` 与模板/布局源包含同一回退流程。
