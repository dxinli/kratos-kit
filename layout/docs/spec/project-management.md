# 项目管理

本文记录研发协作、环境与工具链、生成物与元数据、质量门禁与文档维护的设计与落点；规范性要求见
[`docs/agents/rules/engineering.md`](../agents/rules/engineering.md) 与
[`docs/agents/rules/coding.md`](../agents/rules/coding.md)，架构设计见 [`architecture.md`](./architecture.md)，术语见 [`GLOSSARY.md`](../../GLOSSARY.md)。
Makefile、脚本、`go.mod`、`mise.toml`、`package.json`、`pnpm-lock.yaml` 与 `kratos-kit.toml` 是最终事实源。

**何时读**：上手、配置本地环境、安装或升级工具、准备分支/PR/发布、调整 CI 或文档结构。
**何时改**：协作流程、工具职责与版本事实源、安装/升级方式、环境文件模型、生成物/元数据维护方式、文档分层变化时；同步检查 `engineering.md` 与 `AGENTS.md` 路由。

## 1 研发协作流程

研发默认流程如下；分支、提交与 PR 门禁见 `engineering.md` §5，文档同步顺序见 `AGENTS.md` 全局规则 3。

```mermaid
flowchart LR
  req[需求 / issue] --> design[设计确认]
  design --> branch[短生命周期分支]
  branch --> impl[实现与本地检查]
  impl --> pr[PR + CI 门禁]
  pr --> review[评审与合并]
  review --> release[发布 / 回滚]
```

实现按 rules 执行，本地检查与 CI 同源；评审后合入 `main`；发布时迁移作为独立步骤，应用按镜像版本发布与回退。

## 2 环境与工具链

### 2.1 工具职责与版本事实源

| 工具 / 类别 | 职责 | 版本事实源 | 安装与调用 |
| --- | --- | --- | --- |
| `kratos-kit` | 项目初始化、新增应用（`--service\|--admin\|--interface`）、安装组件、生成 proto/api/data 代码 | 不在项目版本体系内，由团队按发布版本统一管理 | 开发期外部 CLI，按发布版本安装后调用 |
| `make` | 全仓唯一构建入口，编排生成、构建、测试、部署辅助与门禁 | 仓库内 `Makefile`、`Makefile.svc` 与 `script/make-rules/*.mk` | `make <target>`；分类规则见 [`engineering.md`](../agents/rules/engineering.md) §1 |
| Go 工具链 | 编译、测试、依赖管理 | `go.mod` 的 `toolchain` 行 | Go 自身按 `go.mod` 选择；CI 用 setup-go 读 `go.mod` |
| Go 工具（`wire`、proto 插件、`sqlc`、`goose`） | 装配生成、proto 生成、数据层与迁移 | `go.mod` 的 `tool` 指令（及其 `require` 版本） | 经 `go tool <name>` 调用（约束见 `engineering.md` TOOL-02）；`sqlc`/`goose` 由组件安装写入 |
| `mise` | 生成器与 linter（`buf`、openapi 生成器、`golangci-lint`、`shellcheck` 等） | `mise.toml` | mise 由用户安装并在 `PATH` 中；根上下文 Make 把 mise 的 PATH 拼入 |
| Node / `pnpm` | `clients/packages/types` 的 TS 依赖与 TS 生成器（`protoc-gen-es`） | `clients/packages/types/package.json` + `pnpm-lock.yaml` | `make setup` 安装依赖；生成时从 `node_modules/.bin` 入 PATH |
| Docker Compose | 本地 PostgreSQL/Redis/RocketMQ 依赖、集成测试与迁移 | `deploy/compose/docker-compose.dev.yml` | `make up` / `down` / `migrate` / `test-integration`；环境文件由 `.env.<env>` 提供 |

### 2.2 安装与环境初始化

`make setup` 是本地工具链的唯一安装入口，幂等：先 `tools.install`（`go mod download`、`mise install`、`pnpm --dir clients/packages/types install --frozen-lockfile`），再 `deploy.env.init` 从 `.env.example` 生成 `.env.dev`（已存在不覆盖）。前置 Go、mise、Node、pnpm 由用户安装并在 `PATH` 中；CI 复用 `make tools.install`。

### 2.3 典型开发流程

- **初始化与现状**：`kratos-kit project new` 基于内建或指定 layout 生成工程骨架与元数据，`project init` 为已有项目补写元数据；`app list [--json|--check]`、`app component list [<app>]` 查看现状。
- **新增应用与组件**：命令顺序与约束见 `coding.md` §1.6。
- **生成与日常检查**：`make gen` 执行 proto/配置、TS/OpenAPI、sqlc 与 wire 生成流程；构建、测试、集成测试、lint、兼容性检查等目标以 `make help` 为准。应用目录的 `Makefile` include `Makefile.svc`，提供单服务目标。
- **本地运行与迁移**：`make up` 启动本地 PostgreSQL/Redis/RocketMQ（gRPC Proxy 端点 `127.0.0.1:8081`）；`make migrate` 对全部有 `migrations/` 的领域服务执行 goose，单服务在应用目录运行。

完整命令以根 `Makefile` 的 `make help`、各脚本与 `kratos-kit <command> --help` 为准。

### 2.4 CI 与本地一致性

`gates` job 在工具链 setup 后先 `make tools.install` 再 `make ci`；`integration` job 跑 `make test-integration`。两者均使用 `ENV=ci`、入库的 `.env.ci` 与同一份 compose。`buf-breaking` 基线由 workflow 传入（PR 取 base 提交、push 取推送前提交；本地优先 `main`，缺失时对比 `origin/main`）。YAML 只负责 job、step、缓存与 actions，项目工具版本从事实源文件读取，构建、生成与测试命令由 Make 目标承担。

## 3 配置与环境文件

本地与 CI 使用按环境拆分的仓库根文件，`ENV` 变量选择 `.env.<env>`，默认 `dev`：

| 文件 | 用途 | 是否入库 | 来源 |
| --- | --- | --- | --- |
| `.env.example` | 本地默认值模板 | 是 | 项目维护 |
| `.env.dev` | 本地开发环境 | 否 | `make setup` 由 `.env.example` 生成，不覆盖已有文件 |
| `.env.ci` | CI 固定无机密配置 | 是 | 项目维护，CI 通过 `ENV=ci` 选择 |

`script/deploy.sh` 在 `run`、`migrate`、`test-integration` 前读取并导出根 `.env.<env>` 中的变量，不覆盖调用方已设置的 shell/命令行环境变量。未显式提供 `<APP>_DATABASE_DSN` 时，`service` / `admin` 的 DSN 由哪几个 `POSTGRES_*` 变量派生、按什么规则拼接，以 `script/deploy.sh` 为准；经根 `Makefile` 或应用目录 `Makefile` 启动时，组件声明的变量（如 `<APP>_AUTH_SECRET`）在任意工作目录均可从根 `.env.<env>` 与进程环境读取。

环境文件约束见 `engineering.md` §4；运行时配置结构与校验见 [`architecture.md`](./architecture.md) §6 与 `coding.md` §3。业务配置的版本、下发与回滚策略由项目自行定义。

## 4 生成物与元数据

### 4.1 生成物

生成物由 `make gen`（proto/配置 → sqlc → wire）或对应 kratos-kit 命令重新生成并入库；术语见 [`GLOSSARY.md`](../../GLOSSARY.md)，清单、重新生成方式与维护约束见 `engineering.md` TOOL-08，生成流程见 [`architecture.md`](./architecture.md) §5.1。

### 4.2 项目元数据

项目根 `kratos-kit.toml` 是 kratos-kit 的结构化登记表（`schema = 1`）：记录项目名称与 `layout`（git URL layout 另记 `ref`/`commit`）、应用（名称、`layer`、端口、镜像）与已安装组件（名称、来源）；不记录依赖版本、环境前缀、时间戳或工具版本。`layer` 的含义与 `admin` 行为见 [`GLOSSARY.md`](../../GLOSSARY.md) 与 [`architecture.md`](./architecture.md) §2；元数据术语见 `GLOSSARY.md`，写入约束见 `engineering.md` TOOL-07。`project init --reconcile` 只补缺失应用条目，已有项目、应用与组件条目保持不变，命令失败时不写元数据。

### 4.3 项目模板与 kratos-kit 的分工

工程骨架（Makefile、脚本、buf 配置、基础工具版本、CI、文档、`api/` 与 `app/` 目录说明）由项目模板提供；应用骨架、占位契约、组件目录（模板、proto message、装配缝片段）内嵌在 kratos-kit，项目不携带也不覆盖模板。`project new` 排除模板自带的 `kratos-kit.toml`、应用/契约模板内容与生成物，`api/`、`app/` 只保留 README 目录说明；应用单元、装配缝与组件术语见 [`GLOSSARY.md`](../../GLOSSARY.md)。

## 5 质量门禁

本地与 CI 共用根 `Makefile` 的门禁入口（`make ci`、`make test-integration`）；门禁的组成、顺序与实现以根 `Makefile`、`script/make-rules/` 和 `make help` 为准，不在本文复制完整命令清单。CI 约束见 `engineering.md` §3，PR 门禁见 `engineering.md` COLLAB-03，集成测试约束见 `coding.md` TEST-02。

## 6 文档维护

文档分层、写作与变更顺序见 `docs/spec/README.md` 与 `AGENTS.md`，术语口径见 [`GLOSSARY.md`](../../GLOSSARY.md)；设计文档与约束各司其职，不在两处重复。变更时：

- 架构、目录、分层、请求链路、契约生成流程、配置、数据/部署拓扑 → 更新 [`architecture.md`](./architecture.md) 与受影响的 `coding.md`。
- 协作流程、工具与版本事实源、安装升级、环境文件、CI 门禁、生成物/元数据 → 更新本文与受影响的 `engineering.md`。
- 新术语或含义变化 → 更新 `GLOSSARY.md` 及引用处；难以回退的决策 → 写入 `docs/adr/`。
