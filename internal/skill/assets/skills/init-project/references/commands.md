# 命令、JSON、错误恢复与跨 agent 回退指南

本文件列出 init-project 使用的确定性、非交互 `kratos-kit` 命令及其参数、JSON 形状、失败语义，以及没有 skill 宿主的 agent 使用的同一工作流。所有事实来自 `kratos-kit --help` / 子命令 `--help` 与命令 JSON 输出，不读取 kit 源码。

## 命令清单（按流程顺序）

### 0. 安装 skill（可选，任何 agent）

```text
kratos-kit skills install [--scope global|workspace] [--agent claude|agents|all] [--dir <workspace-root>] [--force] [--dry-run] [--json]
```

- `--scope` 默认 `global`（在项目创建前也可用，根为 `$HOME`）；`workspace` 需要项目根（向上最近的 `kratos-kit.toml` 或 `go.mod`，或用 `--dir <workspace-root>` 显式指定），找不到报 `project_root_not_found`。
- `--agent` 默认 `all`：`claude` 安装 `<root>/.claude/skills/init-project/` 与 `<root>/.claude/commands/init-project.md`；`agents`（通用回退）安装 `<root>/.agents/skills/init-project/`（SKILL.md 与 references）；`all` 两者都装。
- 每个 agent 根维护 `.kratos-kit-manifest.json`（如 `.claude/.kratos-kit-manifest.json`、`.agents/.kratos-kit-manifest.json`），记录 kit 拥有的相对路径与 `sha256:` 内容哈希；重装幂等，只更新/清理清单内 kit 资产，不触碰同目录用户文件。
- 目标文件存在、未被清单拥有且非空时报 `install_conflict`；询问用户后才可用 `--force` 声明/覆盖。
- `--dry-run` 只列出 `create` / `update` / `remove` / `unchanged` 计划，不创建目录/清单/文件。`--json` 成功形状：

```json
{
  "ok": true,
  "scope": "global",
  "agent": "all",
  "roots": [{"agent": "claude", "root": "/home/me/.claude", "manifest": "/home/me/.claude/.kratos-kit-manifest.json"}],
  "files": [{"agent": "claude", "path": ".claude/skills/init-project/SKILL.md", "action": "create"}],
  "manifest": ["/home/me/.claude/.kratos-kit-manifest.json"]
}
```

- 安装只写 `.claude` / `.agents` 下的 kit 资产，不修改 `kratos-kit.toml`、`docs/` 或 `AGENTS.md`。

### 1. 目标状态

只检查，不写入：确认目标目录不存在/为空/仅 `.git`，或仅额外预置 `blueprint.toml` 与 `docs/adr/*.md`。已有 `kratos-kit.toml`、其他非空内容或输入冲突时停止并询问。

### 2. 查询预设与组件选项

```text
kratos-kit preset list --json
kratos-kit preset show <ref> --json
kratos-kit preset show <git-url> --preset-ref <ref> --json
kratos-kit app component list --json
```

- `preset list --json` 返回内建预设数组（`name`、`description`、`source`、`extends`、`extra_packs`、`profiles`）。
- `preset show` 接受内建名称、外部本地目录或 git URL；`--preset-ref` 仅用于 git URL。JSON 含合并后的 `profiles`、`apps`、`extra_packs`、`policies`、`doc_template`、`packs`、`extends_chain`、`source`。
- `app component list --json`（无 `<app>`）列出组件目录可用组件（`name`、`category`、`layers`、`requires`、`generator`、`rule_packs`、`description`），不要求项目元数据；带 `<app>` 则读取项目已安装组件。

### 3. 访谈、ADR 与 blueprint

访谈与 ADR 草稿在对话中进行；ADR 写入前必须取得用户明确确认。随后把消费者拥有的蓝图写到 `<target>/blueprint.toml`。

### 4. 校验蓝图

```text
kratos-kit blueprint validate <target>/blueprint.toml --adr-dir <target>/docs/adr --json
```

可选参数：`--preset <ref>`（确认或补全蓝图 preset，来源冲突报 `invalid_preset`）、`--preset-ref <ref>`。
成功 JSON 含 `ok: true`、`path`、`preset`、`packs`、`apps`、`frontends`、`external_systems`、`warnings`。
失败（非零退出）JSON 为 `{"ok": false, "path": "...", "errors": [{"path": "app[0].port", "code": "port_conflict", "message": "..."}]}`；按 field path 修正或询问用户，不静默丢弃。

### 5. 计划预览（只读）

```text
kratos-kit blueprint plan <target>/blueprint.toml --json
kratos-kit project new <target> --module <module> --name <name> --preset <preset> --blueprint <target>/blueprint.toml --dry-run --json
```

- `blueprint plan` 支持 `--preset`、`--preset-ref`、`--adr-dir`、`--project <dir>`；输出 `ok`、`blueprint`、`preset`、`project`、`packs`、`steps`、`warnings`。无项目上下文时步骤全部 `pending`；`--project` 或当前项目内可显示 `satisfied`。
- `project new --dry-run` 做完整预检与计划（含 skeleton 步骤与 `docs` 计划），不创建/修改任何文件或元数据；输出与 `blueprint plan` 一致的 `steps` 并附 `docs`、`packs`、`warnings`。
- 把步骤、应用、组件、文档、激活规则包与警告展示给用户，获得明确执行确认后才继续。

### 6. 执行生成

```text
kratos-kit project new <target> --module <module> --name <name> --preset <preset> --blueprint <target>/blueprint.toml --json
```

- 可选参数：`--env-prefix <PREFIX>`、`--layout <path|url>`、`--ref <ref>`、`--preset-ref <ref>`、`--adr-dir <dir>`、`--dry-run`、`--resume`、`--json`。
- 成功 JSON 含 `ok: true`、`dir`、`name`、`module`、`project`、`preset`、`blueprint`、`packs`、`steps`、`docs`、`warnings`。
- 不要自行创建应用目录、改 `go.mod`、写 `kratos-kit.toml` 或绕过组件安装。

### 7. 校验与交付

```text
kratos-kit app list --check --json
kratos-kit docs check --adr --json
kratos-kit docs check --adr --json --adr-dir <target>/docs/adr
```

- `app list --check` 只读校验元数据 ↔ 项目结构/组件一致性，有漂移时非零退出；不检查或修改文档。
- `docs check --adr` 只检查正式 ADR frontmatter（文件命名 `<4 位数字>-<slug>.md`，首行 frontmatter）；无 frontmatter 的自由格式文档与 `_template.md` 跳过。成功 JSON：`ok`、`checked`、`skipped`、`errors`；校验失败 JSON 使用同一结果对象且 `ok: false`，非零退出。无 `--adr-dir` 时需要项目元数据。
- 可选验证（`go build ./...`、`make gen` 等）必须先获得用户确认；失败按失败处理报告，不绕过。
- 后续显式生成命令（由用户确认后执行）：`kratos-kit gen data <app> --all`、`kratos-kit gen proto <app> --all`、`kratos-kit gen api <app> --all`；各有 `--dry-run` 与 `--check`。
- 文档刷新仅在用户明确要求时执行：先 `kratos-kit docs render --dry-run --json` 预览，再 `kratos-kit docs render --json`。默认跳过已存在文件；只有用户明确要求覆盖时才使用 `kratos-kit docs render --force --json`。支持 `--blueprint <path>`、`--preset <ref>`、`--preset-ref <ref>`。

## 失败、JSON 与恢复

- 所有上述命令非交互、无提示；写命令与 `--dry-run` 支持 `--json`。人类模式诊断写 stderr；`--json` 输出单个 JSON 对象到 stdout，失败也输出单个对象并非零退出。
- 统一失败对象（`preset`、`project new`、`docs render`、`docs check` 的参数/元数据错误、`skills install`）：

```json
{
  "ok": false,
  "error": {
    "code": "invalid_input",
    "message": "可执行提示",
    "details": [{"path": "可选", "code": "可选", "message": "可选"}]
  }
}
```

- `blueprint validate` / `blueprint plan` 的校验失败使用 `{"ok": false, "path": "...", "errors": [...]}`；`docs check --adr` 校验失败使用结果对象 `{"ok": false, "checked": N, "skipped": M, "errors": [...]}`。
- 关键稳定错误码：`invalid_input`、`invalid_preset`、`preset_not_found`、`invalid_blueprint`、`blueprint_not_found`、`metadata_missing`、`metadata_invalid`、`project_not_empty`、`invalid_target`、`tool_preflight_failed`、`resume_conflict`、`step_failed`、`render_failed`、`install_conflict`、`project_root_not_found`、`manifest_invalid`、`install_failed`、`invalid_scope`、`invalid_agent`。完整错误码以各命令 `--help` / `docs/spec` 为准。
- 任何命令非零退出或 `ok: false` 时**停止后续写入**；展示 `error.code` / `error.message` / `error.details` 或 `errors[]`，按提示修正输入后重试。
- `project new` 多步失败保留已完成前缀与一致元数据；错误会给出可执行 `--resume` 命令。使用相同 `<target>`、`--module`、`--preset`、`--blueprint` 等输入加 `--resume` 继续；可先加 `--dry-run` 预览剩余步骤（`kratos-kit project new <target> --module <module> --name <name> --preset <preset> --blueprint <target>/blueprint.toml --resume --dry-run --json`）。不要删除目录重来或伪造成功。
- 若错误为 `install_conflict`，列出冲突路径并询问用户；仅用户同意后才用 `kratos-kit skills install --scope <scope> --agent <agent> --force`（可加 `--dir` / `--json`）覆盖/声明。

## 跨 agent 回退指南（无 skill 宿主）

没有 Claude skill/斜杠命令支持的 agent 读取项目 `AGENTS.md` 的常用命令/路由，或直接使用本指南；流程顺序与 `SKILL.md` 完全一致，不依赖 Claude 专属格式：

1. 阅读 `AGENTS.md`（如存在）并检查目标目录状态；已有项目或冲突内容时停止询问。
2. 查询选项：`kratos-kit preset list --json` → `kratos-kit preset show <candidate> --json` → `kratos-kit app component list --json`。
3. 分轮访谈用户（`interview.md`），按 `adr-triggers.md` 起草 ADR 并在用户明确确认后写入 `<target>/docs/adr/`，组装 `<target>/blueprint.toml`（字段见 `blueprint.md`）。
4. `kratos-kit blueprint validate <target>/blueprint.toml --adr-dir <target>/docs/adr --json` 循环修正直到通过。
5. `kratos-kit blueprint plan <target>/blueprint.toml --json` 与 `kratos-kit project new <target> --module <module> --name <name> --preset <preset> --blueprint <target>/blueprint.toml --dry-run --json` 展示计划并取得用户确认。
6. 执行 `kratos-kit project new <target> --module <module> --name <name> --preset <preset> --blueprint <target>/blueprint.toml --json`；失败按 `--resume` 语义恢复。
7. 校验：`kratos-kit app list --check --json`；有 ADR 时 `kratos-kit docs check --adr --json`；可选构建/生成先征得用户同意。
8. 需要刷新文档时（仅在用户明确要求后）：`kratos-kit docs render --dry-run --json` 预览，再 `kratos-kit docs render --json`；不要在未获明确同意时使用 `--force`。

安装指引：`kratos-kit skills install --scope global --agent all --json` 可把 `SKILL.md`、references 与 `/init-project` 命令安装到 `$HOME/.claude` 与 `$HOME/.agents`；项目内使用 `--scope workspace --agent agents --json`（或 `--dir <workspace-root>`）安装到 `<root>/.agents/skills/init-project/`。已渲染项目的 `AGENTS.md` 指向 `.agents/skills/init-project/SKILL.md`（存在时）以及 `kratos-kit --help` / 各命令 `--json`。
