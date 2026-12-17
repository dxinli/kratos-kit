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

默认流程如下；团队特有的审批层级、发布节奏与分支例外由项目补充定义。

```mermaid
flowchart LR
  req[需求 / issue] --> design[设计确认<br/>同步 docs/spec 与 rules]
  design --> branch[短生命周期分支]
  branch --> impl[实现与本地检查]
  impl --> pr[PR + CI 门禁]
  pr --> review[评审与合并]
  review --> release[发布 / 回滚]
```

1. **需求 / issue**：写清问题、范围与验收标准；可从 issue 或需求单开始。
2. **设计确认**：确定受影响的架构与约束。设计/流程事实变更先更新 `docs/spec/`，约束变更先更新
   `docs/agents/rules/`，再动代码；难以回退的架构/工程决策记录 ADR（见 §6）。
3. **分支**：从 `main` 切短生命周期分支（命名前缀 `feat/`、`fix/`、`docs/`、`refactor/`、`chore/`）；
   `main` 受保护，不直接推送。
4. **实现**：按 [`coding.md`](../agents/rules/coding.md) 与 [`engineering.md`](../agents/rules/engineering.md)
   实现；生成物通过工具重新生成，不手改；本地运行与 CI 同源的检查（见 §5）。
5. **PR**：说明改动、原因与文档同步情况；PR 必须通过 `make ci` 与 `make test-integration`。
6. **评审与合并**：按规则与设计文档评审；合入 `main` 后 CI 的生成物漂移与 `buf breaking` 继续保证一致性与兼容性。
7. **发布 / 回滚**：迁移是独立发布步骤；后端先行、前端滞后，避免同窗口发布破坏性变更；应用按镜像版本发布与回退，
   迁移保持向前兼容（expand / contract），避免依赖不可逆的数据变更。

## 2 环境与工具链

### 2.1 工具职责与版本事实源

| 工具 / 类别 | 职责 | 版本事实源 | 安装与调用 |
| --- | --- | --- | --- |
| `kratos-kit` | 项目初始化、新增应用、安装组件、生成 proto/api/data 骨架 | 不在项目版本体系内，由团队按发布版本统一管理 | 开发期外部 CLI；按发布版本安装后调用 `kratos-kit project` / `app` / `gen` 命令 |
| `make` | 全仓唯一构建入口，编排生成、构建、测试、部署辅助与门禁 | 仓库内 `Makefile`、`Makefile.svc` 与 `script/make-rules/*.mk` | `make <target>`；分类规则见 [`engineering.md`](../agents/rules/engineering.md) §1 |
| Go 工具链 | 编译、测试、依赖管理 | `go.mod` 的 `toolchain` 行 | Go 自身按 `go.mod` 选择；CI 用 setup-go 读 `go.mod` |
| Go 工具（`wire`、proto 插件、`sqlc`、`goose`） | 装配生成、proto 生成、数据层与迁移 | `go.mod` 的 `tool` 指令（及其 `require` 版本） | 一律经 `go tool <name>`；`wire`/proto 插件随项目模板提供，`sqlc`/`goose` 由组件安装写入 |
| `mise` | 生成器与 linter（`buf`、openapi 生成器、`golangci-lint`、`shellcheck` 等） | `mise.toml` | mise 由用户安装并在 `PATH` 中；`make setup` 执行 `mise install`；根上下文 Make 把 mise 的 PATH 拼入；详见 [`engineering.md`](../agents/rules/engineering.md) §2 |
| Node / `pnpm` | `clients/packages/types` 的 TS 依赖与 TS 生成器（`protoc-gen-es`） | `clients/packages/types/package.json` + `pnpm-lock.yaml` | `make setup` 安装依赖；生成时从 `node_modules/.bin` 入 PATH |
| Docker Compose | 本地 PostgreSQL/Redis 等依赖、集成测试与迁移 | `deploy/compose/docker-compose.dev.yml` | `make up` / `down` / `migrate` / `test-integration`；环境文件由 `.env.<env>` 提供 |

版本号只出现在上表中的版本事实源；文档与 workflow YAML 不另写版本号。

### 2.2 安装与环境初始化

`make setup` 是本地工具链的唯一安装入口，幂等，从零装到可构建、可生成：

- 调用 `tools.install`：依次执行 `go mod download`、`mise install`、
  `pnpm --dir clients/packages/types install --frozen-lockfile`；CI 也调用同一目标安装项目依赖。
- 调用 `deploy.env.init`：从 `.env.example` 生成本地 `.env.dev`，已存在时不覆盖。
- 前提：Go、mise、Node、pnpm 由用户安装并需在 `PATH` 中（mise 只管 `mise.toml` 里的工具版本，项目不自动安装前置工具），见根 `Makefile` 的 `setup` 注释。

Go 工具通过 `go.mod` 的 `tool` 指令按需下载（`go mod download` 已覆盖）；组件声明的 `sqlc`/`goose` 随
`app component add` 写入项目 `go.mod`，无需手工安装。升级方式见 [`engineering.md`](../agents/rules/engineering.md) §2。

### 2.3 kratos-kit 的定位与使用

`kratos-kit` 是开发期外部 CLI，不属于项目运行依赖，也不写入项目 `go.mod` / `mise.toml`。它负责：

- 初始化与接入：`kratos-kit project new`、`kratos-kit project init`。
- 应用与组件：`kratos-kit app new`、`app list`、`app component list/add`。
- 代码骨架生成：`kratos-kit gen data|proto|api <app>`。

项目内只读的文件与生成物：

- `kratos-kit.toml` 是项目元数据，由 kratos-kit 唯一写入，人和 agent 只读，不手工编辑；
  通过 kratos-kit 命令变更项目结构、应用与组件。
- 应用模板与组件目录内嵌在 kratos-kit；项目不携带、也不覆盖模板。工程骨架随项目模板生成，
  项目元数据写入项目自己的 `kratos-kit.toml`。
- kratos-kit 生成的编译产物与代码生成物进入版本库，禁止手改；需要更新时重新运行对应 kratos-kit 命令或
  `make gen`。

kratos-kit 的升级由团队按发布版本统一推进，不属于单个项目的 `go.mod` 版本管理范围。

### 2.4 典型开发流程

- **初始化项目**：用 `kratos-kit project new` 基于内建或指定 layout 生成工程骨架与元数据；已有项目用
  `kratos-kit project init` 补写元数据与登记应用。
- **查看现状**：`kratos-kit app list [--json]`、`kratos-kit app list --check`、
  `kratos-kit app component list [<app>]`；已有项目在变更前和后用它确认登记表、文件系统与已装组件状态。
- **新增应用**：`kratos-kit app new <name> --service|--interface` 生成应用骨架与占位契约；不生成 Data/DB/sqlc。
- **安装组件**：先用 `kratos-kit app component list` 查看组件名、允许层、requires 与 generator，再运行
  `kratos-kit app component add <app> <component>...` 装配数据/下游/中间件组件并写入依赖与工具条目；
  `sqlc` 自动解析 `postgres`，重复安装幂等；已有文件但未登记时先由 `kratos-kit app list --check` 识别，
  再使用 `--adopt` 登记并补装配缝；`--dry-run` / `--check` 分别用于预演与校验。
- **生成骨架代码**：表模式先安装 `sqlc`（带 `postgres`）再运行
  `kratos-kit gen data <app> --all|--table <t>...`；下游模式先安装 `grpc-client` 再运行
  `kratos-kit gen data <app> --downstream <app>.<RpcService>`；标准 CRUD proto 由
  `kratos-kit gen proto <app>` 生成，随后运行 `kratos-kit gen api <app>` 生成 API 链路；`gen proto` 只写 proto，
  不运行 buf/wire；interface 的 proto 手写，不经 `gen proto`；编译产物由对应命令或随后的 `make gen` 重生成。
- **日常构建与生成**：`make gen` 统一重生 proto、sqlc、wire；`make build` 构建全部应用到 `_output/bin`；
  `make test` / `make test-integration` / `make lint` 运行门禁；单元内命令（如 `run`、单服务 `migrate`）由
  应用目录的 `Makefile` 转发到 `Makefile.svc`。
- **本地运行与迁移**：`make up` 启动本地依赖，`make migrate` 对全部有 `migrations/` 的领域服务执行 goose 迁移，
  单服务在应用目录运行 `make migrate`。

完整命令清单以根 `Makefile` 的 `make help`、各脚本、`kratos-kit <command> --help` 与
[`engineering.md`](../agents/rules/engineering.md) 为准，本文只描述流程与职责。

### 2.5 CI 与本地一致性

CI 与本地使用同一份命令和版本事实源：

- `gates` job 先调用 `make tools.install` 安装项目依赖，再调用 `make ci`：build → vet → lint → shellcheck →
  test → 生成物漂移 → buf-breaking → compose-config。
- 两个 job 均在 `ENV=ci` 下使用入库的 `.env.ci`；`integration` job 复用同一份 compose，调用 `make test-integration`。
- `buf-breaking` 基线由 workflow 传入：PR 取 base 提交，push 取推送前的提交；本地缺省对比 `main`。
- workflow YAML 只连 job/step/缓存与 actions，不复制命令或版本号；actions 分别从 `go.mod`、`mise.toml`、
  `clients/packages/types/package.json` 读取版本。

约束见 [`engineering.md`](../agents/rules/engineering.md) §3。

## 3 配置与环境文件

本地与 CI 使用按环境拆分的文件（每行 `KEY=VALUE`，`#` 开头为注释），`ENV` 变量选择 `.env.<env>`，默认 `dev`：

| 文件 | 用途 | 是否入库 | 来源 |
| --- | --- | --- | --- |
| `.env.example` | 本地默认值模板 | 是 | 项目维护 |
| `.env.dev` | 本地开发环境 | 否 | `make setup` 由 `.env.example` 生成，不覆盖已有文件 |
| `.env.ci` | CI 固定无机密配置 | 是 | 项目维护，CI 通过 `ENV=ci` 选择 |

生产不使用 `.env` 文件：真实环境变量由部署平台或密钥管理注入进程环境。

`script/deploy.sh` 在 `run`、`migrate`、`test-integration` 前加载并导出 `.env.<env>` 中的全部变量（不参与生产运行时）；
shell/命令行已设置的变量优先。`<APP>_DATABASE_DSN` 未显式提供时由 `script/deploy.sh` 的 `app_dsn()` 按 app 名派生；
组件声明的变量（如 `<APP>_AUTH_SECRET`、`<APP>_DATA_REDIS_ADDR`）在任意工作目录（包括进入应用目录执行单元命令时）都能读到。
应用代码不读取 `.env` 文件。

运行时配置结构、环境变量占位符与校验规则见 [`architecture.md`](./architecture.md) §6 与
[`coding.md`](../agents/rules/coding.md) §3；环境文件约束见 [`engineering.md`](../agents/rules/engineering.md) §4。
业务配置的版本、下发与回滚策略由项目自行定义。

## 4 生成物与元数据

### 4.1 生成物

以下内容属于生成物，进入版本库但禁止手改；修改源头后由工具重新生成：

- proto 生成物：`api/**/*.pb.go`、`*_grpc.pb.go`、`*_http.pb.go`。
- 启动配置生成物：各应用的 `internal/conf/conf.pb.go`。
- 装配生成物：各应用的 `cmd/wire_gen.go`。
- 前端与契约生成物：`clients/packages/types/src/gen/**`、`docs/openapi/openapi.yaml`。
- 数据层生成物：sqlc 生成的代码与模型（由 sqlc 组件配置决定）。

重新生成的入口是 `make gen`（proto → sqlc → wire）或对应的 kratos-kit 命令；CI 用
`make gen && git diff --exit-code` 检测漂移。生成物的手工修改会被下一次生成覆盖或被漂移检测阻断。

### 4.2 项目元数据

项目根 `kratos-kit.toml` 是 kratos-kit 的结构化登记表，顶层 `schema = 1`，记录项目（名称、layout、ref、commit）、
应用（名称、层、端口、镜像）与已安装组件（名称、来源）。它只记录结构与来源，不记录依赖版本、环境前缀、
时间戳或工具版本；版本以 `go.mod` / `mise.toml` 为准。

写入规则：

- kratos-kit 是唯一写入者；人/agent 只读，不手工修改。
- 项目创建与变更通过 kratos-kit 命令完成（`project new/init`、`app new`、`app component add`、`gen *`）；
  已有项目可用 `project init` 建立元数据，或 `--reconcile` 只补缺失的应用条目。
- 写命令失败会回滚，不留下半完成的元数据或文件改动。

### 4.3 项目模板与 kratos-kit 的分工

- 项目模板只提供工程骨架与工具配置：Makefile、脚本、buf 配置、基础工具版本、CI、文档、
  `api/` 与 `app/` 目录说明。
- 应用骨架、占位契约、组件目录（模板、proto message、装配缝片段）内嵌在 kratos-kit；项目不携带也不覆盖模板。
- `project new` 初始化时排除模板自带的 `kratos-kit.toml`、应用/契约模板内容与生成物，写出项目结构与元数据；
  `api/`、`app/` 只保留 README 目录说明，应用由 `app new` 生成。

## 5 质量门禁

本地与 CI 共用一套门禁，顺序与实现在根 `Makefile` 与 `script/make-rules/`：

- `make gen` / 生成物漂移：保证 proto、sqlc、wire 与生成 TS/OpenAPI 与源一致。
- `make test`：单元测试（`go test -race`），覆盖 `biz` 纯逻辑；进 PR 门禁。
- `make test-integration`：真 PostgreSQL 集成测试，覆盖 `data` 与跨服务事务；进 PR 门禁。
- `make lint`：golangci-lint、跨服务边界检查与 shellcheck；`make buf-breaking` 对比基线（本地 `main`，CI 为 PR base / push 前提交）拒绝破坏性契约变更。
- `make ci`：聚合 build → vet → lint → shellcheck → test → 生成物漂移 → buf-breaking → compose-config。
- `make compose-config`：校验本地 compose 文件。

分层与测试范围见 [`coding.md`](../agents/rules/coding.md) §4；CI 约束见
[`engineering.md`](../agents/rules/engineering.md) §3。每个 PR 必须通过 `make ci` 与 `make test-integration`。

## 6 文档维护

### 6.1 文档分层

| 文档 | 回答的问题 | 性质 | 事实源 |
| --- | --- | --- | --- |
| `AGENTS.md` / `CLAUDE.md` | 从哪开始、去哪读、全局不可违背项 | 入口 + 路由 | 无正文；只导航 |
| `docs/spec/` | 系统/流程现在或默认是什么样、如何协作、为什么 | 当前事实与设计基线，陈述句 | 代码、Makefile、buf 配置、proto、`go.mod`、`mise.toml` 等 |
| `docs/agents/rules/` | 什么必须/禁止、作用范围、如何检查 | 规范/约束，祈使句、可判定 | 规则本身唯一正文 |
| `docs/adr/` | 当时为什么选这个方案、放弃了什么 | 决策历史 | 决策本身 |
| `GLOSSARY.md` | 术语与禁用同义词 | 术语唯一口径 | 术语本身 |

本文与 [`architecture.md`](./architecture.md) 位于 `docs/spec/`，是项目当前设计文档；项目特有设计、
业务规格追加到 `docs/spec/` 的“项目补充”小节或新增规格文件，不改写已有设计语义；项目特有约束按同样格式追加到
`docs/agents/rules/`。分层说明见 [`docs/spec/README.md`](./README.md)。

### 6.2 agent 阅读与写入顺序

- **规划 / 理解改动**：先读 `docs/spec/` 的相关设计，确定改动位置、影响范围与需要同步的文档。
- **实现**：对照 `docs/agents/rules/` 的对应条目；规则是规范性要求的唯一正文。
- **冲突 / 历史**：查 `docs/adr/`；代码与配置是最终事实源，文档与事实源不一致时回修文档。
- **变更顺序**：设计/流程事实先改 `docs/spec/`，约束先改 `docs/agents/rules/`，再改代码；只改代码不改文档的 PR
  视为不完整。
- **增量写法**：新增/修改 rule 写成“单一可判定断言 + 作用范围 + 真实检查方式（若有）”，保留稳定编号
  （`API-*` 不重排，新条目按领域前缀编号）；设计文档开头写“何时读 / 何时改”，用陈述句写当前事实/默认基线，
  每节链接唯一事实源，不复制规则正文、工具版本号与完整命令清单。

### 6.3 何时更新哪份文档

- 架构、目录、分层、请求链路、契约生成链路、配置结构、数据/部署拓扑变化 → 更新
  [`architecture.md`](./architecture.md) 与受影响的 [`coding.md`](../agents/rules/coding.md) 条目。
- 协作流程、工具职责/版本事实源、安装与升级、环境文件模型、CI 门禁、生成物/元数据维护变化 → 更新本文与受影响的
  [`engineering.md`](../agents/rules/engineering.md) 条目。
- 新术语或术语含义变化 → 只改 `GLOSSARY.md`。
- 难以回退的架构/工程决策（技术选型、边界划分、生成机制等）→ 写 `docs/adr/`，并同步设计文档。
- 需求级变更（如果项目维护独立需求文档）→ 按项目约定记录。
