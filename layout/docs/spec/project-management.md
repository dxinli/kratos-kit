# 项目管理

本文描述本项目的研发协作、环境与工具链设计：工作如何流转、工具如何分工与安装、生成物与元数据
由谁维护、文档如何分层。规范性“必须/禁止”的唯一正文在
[`docs/agents/rules/engineering.md`](../agents/rules/engineering.md)（工程与协作）与
[`docs/agents/rules/coding.md`](../agents/rules/coding.md)（配置、测试等）；架构设计见
[`architecture.md`](./architecture.md)。Makefile、脚本、`go.mod`、`mise.toml`、`package.json` 与
`kratos-kit.toml` 是最终事实源。

**何时读**：入职上手、配置本地环境、安装或升级工具、准备分支/PR/发布、调整 CI 或文档结构时。
**何时改**：协作流程、工具职责与版本事实源、安装/升级方式、环境文件模型、生成物/元数据维护方式、文档分层发生变化时；
同步检查 [`engineering.md`](../agents/rules/engineering.md) 与 `AGENTS.md` 路由。

## 1 研发协作流程

默认流程如下；分支、提交与 PR 门禁约束见 `engineering.md` §5，文档同步顺序见 `AGENTS.md` 全局规则 3。

```mermaid
flowchart LR
  req[需求 / issue] --> design[设计确认]
  design --> branch[短生命周期分支]
  branch --> impl[实现与本地检查]
  impl --> pr[PR + CI 门禁]
  pr --> review[评审与合并]
  review --> release[发布 / 回滚]
```

- 需求写清问题、范围与验收标准；设计确认后先更新 `docs/spec/`（事实）与 `docs/agents/rules/`（约束），再动代码。
- 实现按 rules 执行，生成物由工具重新生成；本地检查与 CI 同源（见 §5）。
- 评审后合入 `main`；发布时迁移作为独立步骤，应用按镜像版本发布与回退，迁移保持 expand / contract 向前兼容。

## 2 环境与工具链

### 2.1 工具职责与版本事实源

| 工具 / 类别 | 职责 | 版本事实源 | 安装与调用 |
| --- | --- | --- | --- |
| `kratos-kit` | 项目初始化、新增应用（`--service|--interface`；`admin` 使用 `--service`）、安装组件、生成 proto/api/data 骨架 | 不在项目版本体系内，由团队按发布版本统一管理 | 开发期外部 CLI，按发布版本安装后调用 |
| `make` | 全仓唯一构建入口，编排生成、构建、测试、部署辅助与门禁 | 仓库内 `Makefile`、`Makefile.svc` 与 `script/make-rules/*.mk` | `make <target>`；分类规则见 [`engineering.md`](../agents/rules/engineering.md) §1 |
| Go 工具链 | 编译、测试、依赖管理 | `go.mod` 的 `toolchain` 行 | Go 自身按 `go.mod` 选择；CI 用 setup-go 读 `go.mod` |
| Go 工具（`wire`、proto 插件、`sqlc`、`goose`） | 装配生成、proto 生成、数据层与迁移 | `go.mod` 的 `tool` 指令（及其 `require` 版本） | 一律经 `go tool <name>`；`sqlc`/`goose` 由组件安装写入 |
| `mise` | 生成器与 linter（`buf`、openapi 生成器、`golangci-lint`、`shellcheck` 等） | `mise.toml` | mise 由用户安装并在 `PATH` 中；根上下文 Make 把 mise 的 PATH 拼入 |
| Node / `pnpm` | `clients/packages/types` 的 TS 依赖与 TS 生成器（`protoc-gen-es`） | `clients/packages/types/package.json` + `pnpm-lock.yaml` | `make setup` 安装依赖；生成时从 `node_modules/.bin` 入 PATH |
| Docker Compose | 本地 PostgreSQL/Redis 等依赖、集成测试与迁移 | `deploy/compose/docker-compose.dev.yml` | `make up` / `down` / `migrate` / `test-integration`；环境文件由 `.env.<env>` 提供 |

版本号只出现在上表中的版本事实源，具体约束见 `engineering.md` §2。

### 2.2 安装与环境初始化

`make setup` 是本地工具链的唯一安装入口，幂等，从零装到可构建、可生成：先调用 `tools.install`
（`go mod download`、`mise install`、`pnpm --dir clients/packages/types install --frozen-lockfile`），
再调用 `deploy.env.init` 从 `.env.example` 生成本地 `.env.dev`（已存在不覆盖）。
前置工具 Go、mise、Node、pnpm 由用户安装并在 `PATH` 中；CI 复用 `make tools.install`。
Go 工具按需从 `go.mod` 下载，组件声明的 `sqlc`/`goose` 随 `app component add` 写入 `go.mod`。

### 2.3 kratos-kit 的定位

`kratos-kit` 是开发期外部 CLI，不属于项目运行依赖，也不写入项目 `go.mod` / `mise.toml`（见 `engineering.md`
TOOL-11）；其升级由团队按发布版本统一推进。它负责初始化项目、管理应用与组件、生成代码骨架（用法约束见
`coding.md` §1.6）。应用模板与组件目录内嵌在 kratos-kit，项目不携带也不覆盖模板；项目根 `kratos-kit.toml`
是 kratos-kit 唯一维护的结构化登记表（见 `engineering.md` TOOL-12 与 §4.2）。

### 2.4 典型开发流程

`admin` 应用使用 `kratos-kit app new <name> --service` 生成，与 `service` 共用骨架和 `app/service/<svc>` 目录形态，按职责（面向运营侧、更高数据权限/隔离要求）区分；详见 [`architecture.md`](./architecture.md) §2。

- **初始化项目**：用 `kratos-kit project new` 基于内建或指定 layout 生成工程骨架与元数据；已有项目用
  `kratos-kit project init` 补写元数据与登记应用。
- **查看现状**：`kratos-kit app list [--json]`、`kratos-kit app list --check`、`kratos-kit app component list [<app>]`。
- **新增应用、组件与骨架**：命令顺序与约束见 `coding.md` §1.6；`--dry-run` / `--check` 用于预演与校验。
- **日常构建、生成与测试**：`make gen` 统一重生 proto、sqlc、wire；`make build` / `test` / `test-integration` /
  `lint` / `buf-breaking` 详见 `make help`；单元内命令（如 `run`、单服务 `migrate`）由应用目录的
  `Makefile` 转发到 `Makefile.svc`。
- **本地运行与迁移**：`make up` 启动本地依赖，`make migrate` 对全部有 `migrations/` 的领域服务执行 goose 迁移，
  单服务在应用目录运行 `make migrate`。

完整命令以根 `Makefile` 的 `make help`、各脚本与 `kratos-kit <command> --help` 为准。

### 2.5 CI 与本地一致性

CI 与本地使用同一份命令和版本事实源（见 `engineering.md` §2、§3）：

- `gates` job 调用 `make tools.install` 安装项目依赖，再调用 `make ci` 执行门禁。
- 两个 job 均在 `ENV=ci` 下使用入库的 `.env.ci`；`integration` job 复用同一份 compose，调用 `make test-integration`。
- `buf-breaking` 基线由 workflow 传入：PR 取 base 提交，push 取推送前的提交；本地缺省对比 `main`。
- workflow YAML 只连 job/step/缓存与 actions，从 `go.mod`、`mise.toml`、`clients/packages/types/package.json` 读取版本。

## 3 配置与环境文件

本地与 CI 使用按环境拆分的文件（每行 `KEY=VALUE`，`#` 开头为注释），`ENV` 变量选择 `.env.<env>`，默认 `dev`：

| 文件 | 用途 | 是否入库 | 来源 |
| --- | --- | --- | --- |
| `.env.example` | 本地默认值模板 | 是 | 项目维护 |
| `.env.dev` | 本地开发环境 | 否 | `make setup` 由 `.env.example` 生成，不覆盖已有文件 |
| `.env.ci` | CI 固定无机密配置 | 是 | 项目维护，CI 通过 `ENV=ci` 选择 |

`script/deploy.sh` 在 `run`、`migrate`、`test-integration` 前加载并导出 `.env.<env>` 中的全部变量（shell/命令行已设置的变量优先）；
`<APP>_DATABASE_DSN` 未显式提供时由 `script/deploy.sh` 的 `app_dsn()` 按 app 名派生；组件声明的变量
（如 `<APP>_AUTH_SECRET`）在任意工作目录都能读到。

环境文件约束见 `engineering.md` §4；运行时配置结构与校验见 [`architecture.md`](./architecture.md) §6 与 `coding.md` §3。
业务配置的版本、下发与回滚策略由项目自行定义。

## 4 生成物与元数据

### 4.1 生成物

生成物进入版本库，由工具重新生成（约束见 `engineering.md` TOOL-13、CI-04）：

- proto 生成物：`api/**/*.pb.go`、`*_grpc.pb.go`、`*_http.pb.go`。
- 启动配置生成物：各应用的 `internal/conf/conf.pb.go`；装配生成物：`cmd/wire_gen.go`。
- 前端与契约生成物：`clients/packages/types/src/gen/**`、`docs/openapi/openapi.yaml`。
- 数据层生成物：sqlc 生成的代码与模型。

重新生成的入口是 `make gen`（proto → sqlc → wire）或对应的 kratos-kit 命令。

### 4.2 项目元数据

项目根 `kratos-kit.toml` 是 kratos-kit 的结构化登记表，顶层 `schema = 1`，记录项目（名称、layout、ref、commit）、
应用（名称、层、端口、镜像）与已安装组件（名称、来源）；`admin` 应用经 `--service` 生成，目录与元数据 `layer` 均为 `service`。它只记录结构与来源，不记录依赖版本、环境前缀、
时间戳或工具版本；版本以 `go.mod` / `mise.toml` 为准。写入规则见 `engineering.md` TOOL-12；
`project init --reconcile` 只补缺失的应用条目，写命令失败回滚，不留下半完成状态。

### 4.3 项目模板与 kratos-kit 的分工

工程骨架（Makefile、脚本、buf 配置、基础工具版本、CI、文档、`api/` 与 `app/` 目录说明）由项目模板提供；
应用骨架、占位契约、组件目录（模板、proto message、装配缝片段）内嵌在 kratos-kit。
`project new` 初始化时排除模板自带的 `kratos-kit.toml`、应用/契约模板内容与生成物，`api/`、`app/` 只保留
README 目录说明。

## 5 质量门禁

本地与 CI 共用一套门禁，实现在根 `Makefile` 与 `script/make-rules/`，具体目标见 `make help`：

- `make gen` / 生成物漂移：保证 proto、sqlc、wire 与生成 TS/OpenAPI 与源一致。
- `make test`：单元测试（`go test -race`），覆盖范围见 `coding.md` §4；进 PR 门禁。
- `make test-integration`：真 PostgreSQL 集成测试；进 PR 门禁。
- `make lint`：golangci-lint、跨服务边界检查与 shellcheck；`make buf-breaking` 拒绝破坏性契约变更。
- `make ci`：聚合 build → vet → lint → shellcheck → test → 生成物漂移 → buf-breaking → compose-config。
- `make compose-config`：校验本地 compose 文件。

CI 约束见 `engineering.md` §3；PR 门禁约束见 `engineering.md` COLLAB-03。

## 6 文档维护

### 6.1 文档分层

文档分层与术语口径见 `docs/spec/README.md` 与 `GLOSSARY.md`；入口与路由见 `AGENTS.md`。
设计文档记录当前事实、设计与落点，约束正文记录规范性要求；两者各自是所在层的唯一正文，不互相复制。

### 6.2 何时更新哪份文档

- 架构、目录、分层、请求链路、契约生成链路、配置结构、数据/部署拓扑变化 → 更新
  [`architecture.md`](./architecture.md) 与受影响的 `coding.md` 条目。
- 协作流程、工具职责/版本事实源、安装与升级、环境文件模型、CI 门禁、生成物/元数据维护变化 → 更新本文与受影响的
  `engineering.md` 条目。
- 新术语或术语含义变化 → 只改 `GLOSSARY.md`；难以回退的决策 → 写 `docs/adr/`；需求级变更按项目约定记录。
- 文档写作与变更顺序见 `AGENTS.md` 的全局规则与“agent 阅读与写入顺序”。