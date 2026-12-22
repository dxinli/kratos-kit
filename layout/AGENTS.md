# AGENTS.md

本文只记录**全局规则、协作约定与文件路由**。

## 项目

本项目是 Go + Kratos v3 的 monorepo 工程。

1. 前端

`clients/<name>`，`package` 是共享库，其他每个子目录代表一个前端应用。

2. 后端

Kratos 把应用分为五种 layer，应用按 `app/<layer>/<name>` 组织；项目当前使用其中三种：

- `service`：领域服务，只开 gRPC 对内服务，持有业务规则与数据权威；
- `admin`：区别于 service，面向运营侧的服务，通常数据权限更高，隔离带来更好的代码级安全；
- `interface`：接入层 BFF，接受来自用户的请求，只暴露 HTTP，负责端视图、聚合、鉴权前置与下游协议转换。

上述三类应用必须使用 `kratos-kit` 创建，不按个人习惯另造布局。其余 layer 需要时按 Kratos 官方文档调研后带着方案让用户决策。

- 全仓库共用根目录一个 `go.mod`；新增服务不建 `go.mod`，依赖加到根模块。

## 文档分层与路由

**约束（按任务读）**

- 架构、目录与代码组织、kratos-kit 应用/组件/生成约束、API 契约、配置、测试约束：@docs/agents/rules/coding.md
- Makefile、工具链、CI 门禁、环境文件与协作约束：@docs/agents/rules/engineering.md
- 决策记录、ADR 触发条件、格式与状态：@docs/agents/rules/adr.md
<!-- kratos-kit:rule-packs-index -->

**设计与现状**

- 架构设计基线、目录、请求链路、契约生成、配置、部署：@docs/spec/architecture.md
- 研发协作、环境与工具链、环境文件、生成物与元数据、质量门禁、文档维护：@docs/spec/project-management.md
- 规格分层与项目补充约定：@docs/spec/README.md

**项目元数据**：[`kratos-kit.toml`](./kratos-kit.toml)；写入与维护约束见 `docs/agents/rules/engineering.md` TOOL-07。

**术语与决策**：根目录 `GLOSSARY.md`；决策记录 `docs/adr/`；项目规格与补充约定见 `docs/spec/README.md`。

### 任务 → 规则路由

| 任务 | 读取 |
| --- | --- |
| 应用/组件/协议/配置/测试/错误模型/命名/依赖方向 | 核心 `coding.md` |
| 构建/工具链/CI/环境/协作 | 核心 `engineering.md` |
| 决策记录、ADR 触发与格式 | 核心 `adr.md` |
<!-- kratos-kit:rule-pack-routes -->

## 常用命令

- 构建、生成、测试与门禁：`make help`（根 `Makefile`）。
- 应用、组件与骨架生成：`kratos-kit <command> --help`；典型流程见 `docs/spec/project-management.md` §2.3，使用约束见 `docs/agents/rules/coding.md` §1.6。
- 文档渲染：`kratos-kit docs render`（默认跳过已有文件；`--force` 覆盖受管输出；`--dry-run` 仅输出计划）。
- 没有专用 skill 的 agent：先读 `.agents/skills/init-project/SKILL.md`（如已安装；`kratos-kit skills install --scope workspace --agent agents` 或 `--scope global --agent all` 安装），或用 `kratos-kit --help` 与各命令的 `--json` 输出发现同一流程：
  1. 查询选项：`kratos-kit preset list --json` → `kratos-kit preset show <ref> --json` → `kratos-kit app component list --json`。
  2. 与用户分轮访谈并给出默认值（选项来自 kit 输出，不编造决策）；按 `docs/agents/rules/adr.md` 起草 ADR，经用户明确确认后写入 `docs/adr/`，再组装消费者拥有的 `blueprint.toml`。
  3. 校验与预览：`kratos-kit blueprint validate blueprint.toml --adr-dir docs/adr --json` → `kratos-kit blueprint plan blueprint.toml --json` → `kratos-kit project new <dir> --module <module> --name <name> --preset <ref> --blueprint blueprint.toml --dry-run --json`；展示计划并获得确认。
  4. 执行：`kratos-kit project new <dir> --module <module> --name <name> --preset <ref> --blueprint blueprint.toml --json`；失败时按错误提示使用相同输入与 `--resume` 继续。
  5. 校验与交付：`kratos-kit app list --check --json`；有 ADR 时 `kratos-kit docs check --adr --json`；需要刷新文档时显式运行 `kratos-kit docs render --json`（默认跳过已有文件，仅在用户明确要求时用 `--force`）。

## 全局规则

1. 技术决策以 Kratos 官方文档与官方 `kratos-layout` 为准；官方与仓库约束冲突时不得自行裁决，带着提议让用户决策。
2. 代码、文档、脚本都必须唯一事实源；同一条规则只在一处维护，禁止复制。
3. 文档变更顺序：设计/流程事实先改 `docs/spec/`，约束先改 `docs/agents/rules/`，再动代码；只改代码不改文档的 PR 视为不完整。

## agent 阅读与写入顺序

- **规划 / 理解改动**：先读 `docs/spec/` 的设计，确定改动位置、影响范围与需同步的文档。
- **实现**：对照 `docs/agents/rules/`；规则是规范性要求的唯一正文。
- **冲突 / 历史**：查 `docs/adr/`；代码、Makefile、配置等是最终事实源，文档与事实源不一致时回修文档。
- **增量 rule**：单条可判定断言 + 作用范围 + 真实存在的检查方式（存在时）；保留已有编号（`API-*` 不重排），新条目按领域前缀编号；理由放设计文档或 ADR。
- **设计文档**：开头写“何时读 / 何时改”，陈述句写当前事实与设计，每节链接唯一事实源；不复制规则正文、工具版本号与完整命令清单。

## 本文件的维护

- 目标 ≤ 12KB；超过说明正文漏进来了。
