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

- `--scope` 默认 `global`（可用在项目创建之前）；`workspace` 需要项目根（向上最近的 `kratos-kit.toml` 或 `go.mod`，或显式 `--dir`），无项目根报错。
- `--agent` 默认 `all`，安装目标：
  - `claude`：`<root>/.claude/skills/init-project/` 与 `<root>/.claude/commands/init-project.md`。
  - `agents`（跨 agent 通用回退）：`<root>/.agents/skills/init-project/`（含 `SKILL.md` 与 references）。
  - `<root>`：global 为 `$HOME`；workspace 为项目根或 `--dir`。
- 安装目录内维护 kit 清单（如 `.kratos-kit-manifest.json`），记录 kit 拥有的相对路径与内容哈希；重装/升级只更新清单内文件并清理清单中已移除的旧文件，不触碰同目录其他用户文件。目标文件存在但不在清单中且非空时，报 `install_conflict` 并停止（询问后再用 `--force`），不覆盖消费者文件。
- 安装是幂等的；`--dry-run` 列出 `create`/`update`/`remove`/`unchanged` 动作与目标路径，不写文件。`--json` 输出 `{ok, scope, agent, roots, files:[{path, action}], manifest}`。
- 安装的 skill 是 kit 拥有的资产，不是消费者文档；`skills install` 不修改 `kratos-kit.toml`、`docs/` 或 `AGENTS.md`。不支持的 agent 通过下一节回退流程发现同一入口；已渲染项目的 `AGENTS.md` 核心路由包含指向 `kratos-kit --help`、JSON 命令与 `.agents/skills/init-project/SKILL.md`（存在时）的通用说明，不依赖特定 agent 产品。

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
- 跨 agent 回退：没有 skill 支持的 agent 读取 `AGENTS.md` 核心路由即可发现流程入口，按 `preset list/show --json` → `blueprint validate/plan --json` → `project new --preset --blueprint --dry-run` → 执行 → `app list --check` → `docs render`（需要时）顺序调用；不依赖 Claude 专属格式。`skills install` 的 `.agents/skills` 安装与 CLI 输出提供同一份指南。

## 边界与禁止项

- skill/agent 不直接写 `kratos-kit.toml`、生成代码、组件装配、`go.mod`/`mise.toml` 依赖条目或受管渲染文档；这些必须经 kit 命令。
- skill/agent 不自行决定预设/端口/组件/依赖/ADR；缺输入或冲突时停止询问。
- skill 不调用 `docs render --force` 覆盖消费者已编辑文档，除非用户明确要求。
- 前端本阶段不生成代码；skill 只把声明写入 blueprint 并解释其进入文档/架构图。
- 不引入交互式 CLI wizard；skill 的访谈发生在 agent 对话层，CLI 始终非交互。