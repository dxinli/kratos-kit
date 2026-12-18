# 架构设计

本文描述本项目的架构设计：系统由哪些部分组成、各部分如何协作、当前实现的落点与关键理由。
这里只写“是什么 / 为什么 / 在哪里”；“必须 / 禁止 / 数值策略”的唯一正文在
[`docs/agents/rules/coding.md`](../agents/rules/coding.md)（编码与契约）与
[`docs/agents/rules/engineering.md`](../agents/rules/engineering.md)（工程与协作）。
代码、Makefile、buf 配置、proto、`go.mod`、`mise.toml` 等是最终事实源；本文与事实源不一致时以事实源为准并回修本文。

**何时读**：规划新增应用/组件、调整模块边界、改 API 契约与生成链路、改配置或数据访问方案、排查跨层依赖与请求链路时。
**何时改**：应用类型与分层职责、目录结构、契约生成链路、配置结构、数据所有权与一致性策略、运行拓扑或技术选型发生变化时；同步检查受影响的 rules 与 `AGENTS.md` 路由。

> **说明**：本文记录本项目当前的架构设计与约定（含事件、开放接口、观测等）。应用骨架由 kratos-kit 生成，
> 当前 `app new` / `app component add` 实际生成的内容以 kratos-kit 发布版本为准；尚未生成的部分按本文设计由项目实现。

## 1 系统概览

Go + Kratos 的 monorepo 工程，全仓一个 Go module。系统按两种运行形态组织应用单元：gRPC 领域形态（`service`、`admin`）与 HTTP 接入形态（`interface`）：

- `app/service/<svc>`：`service` 为领域服务，只开 gRPC，持有业务规则与数据权威；`admin` 为面向运营侧的服务，数据权限更高、代码级隔离要求更高，同样经 `kratos-kit app new <name> --service` 生成，沿用 `app/service/<svc>` 骨架与目录形态，仅职责与权限边界不同。
- `app/interface/<svc>`：接入层 / BFF，只暴露 HTTP，负责端视图、聚合、鉴权前置与下游协议转换，不直连数据库。

服务之间只走 gRPC；对外契约集中在 `api/<svc>/v1/`；后端数据权威是 PostgreSQL，Redis 只放可丢数据，
RocketMQ 承载领域事件。

```mermaid
flowchart LR
  client[客户端 / 前端] -->|HTTP / OpenAPI| bff[app/interface BFF]
  bff -->|gRPC| svc[gRPC 领域服务 service / admin]
  svc -->|pgx / sqlc| pg[(PostgreSQL)]
  svc -->|缓存| redis[(Redis)]
  svc -->|outbox| mq[(RocketMQ)]
  bff -.->|共享类型| types[clients/packages/types]
```

工程骨架由项目模板生成；应用骨架、契约占位与组件由 kratos-kit 生成（模板与组件目录内嵌在 kratos-kit）。
项目结构与应用/组件登记见 [`project-management.md`](./project-management.md) 的“生成物与元数据”。

## 2 应用类型与分工

| 维度 | `app/service/<svc>`（领域服务） | `app/interface/<svc>`（接入层 / BFF） |
| --- | --- | --- |
| 角色 | 业务规则与数据权威 | 端视图、聚合、鉴权前置与协议转换 |
| 入站传输 | 只 gRPC | 只 HTTP/JSON |
| 出站依赖 | PG（pgx/sqlc）、outbox、外部依赖端口 | 下游服务 gRPC client |
| `internal/data` | 仓储、`Tx`、`sqlcgen`、写路径、外部适配器 | 每下游 RPC service 一个适配器，各自持连接 |
| `internal/server` | `grpc.Server`、scope 解析 | `http.Server`、scope 注入、authz 中间件 |
| migrations / sqlc | 有 | 无 |
| proto HTTP 注解 | 禁止 | 必须有 |
| OpenAPI / TS 类型 | 不生成 | 生成并只暴露本层 |
| 权限判断 | 不做；只做数据范围过滤 | 按 operation 集中执行；漏声明拒绝 |
| 数据范围 | 从 metadata 解析，作为 Repo 第一参数 | 从签名头解析，随下游 metadata 注入 |
| 错误归属 | 定义并返回本服务业务错误 | 只定义调用下游前的自产拒绝；下游原样透传 |
| 业务裁决 | 全部在本层 | 不做「是否允许」；只裁剪、拼装、转换 |
| 启动配置 | `server` + `data`（DSN） | `server` + `clients`（下游地址） |
| 健康检查 | gRPC health | `/healthz` 只回答进程活着 |

领域服务需要调用其他服务时，下游 client 放在本服务 `internal/data`，与仓储同层，不新建 `client` 层。

`admin` 与 `service` 同属 gRPC 领域形态：由 `kratos-kit app new <name> --service` 生成，目录沿用 `app/service/<svc>`，
`kratos-kit.toml` 的 `layer` 记为 `service`；上表 `service` 列的形态、依赖与约束对 `admin` 同样适用，区别在职责与数据权限边界。

## 3 目录组织

### 3.1 根目录

| 路径 | 用途 |
| --- | --- |
| `AGENTS.md` / `CLAUDE.md` | agent 入口与路由 |
| `GLOSSARY.md` | 结构/文档术语与禁用同义词 |
| `Makefile` / `Makefile.svc` | 根构建入口 / 单元共享规则 |
| `go.mod` / `go.sum` | 唯一 Go module（含 Go 与 Go 工具版本） |
| `mise.toml` | 生成器与 linter 版本 |
| `.golangci.yml` | lint 与 `depguard` 边界规则（约束见 `coding.md` §1.2） |
| `script/` | Makefile 规则、检查脚本、部署与环境脚本 |
| `.github/workflows/ci.yml` | CI 的 job/step/缓存 |
| `buf.yaml` / `buf.lock` / `buf.gen*.yaml` | proto 模块与生成模板 |
| `api/` | 对外契约与生成的 Go（见 §3.3） |
| `app/` | 应用服务（见 §3.2、§2） |
| `pkg/` | 跨服务复用的机制代码 |
| `clients/` | 前端与共享 TS 包 |
| `deploy/` | Docker Compose 与单元服务定义 |
| `docs/` | 设计文档（`spec/`）、约束（`agents/rules/`）、决策记录（`adr/`）与 OpenAPI |
| `_output/` | 构建产物，不提交；`make clean` 清理 |

根目录新增、删除或改变职责时同步更新本文与 `AGENTS.md` 路由。

### 3.2 应用单元

```
app/<layer>/<svc>/
├── Makefile                          # 只 include ../../../Makefile.svc
├── cmd/
│   ├── main.go                       # 启动装配
│   ├── wire.go                       # 聚合 ProviderSet
│   └── wire_gen.go                   # 生成物
├── configs/config.yaml               # 启动配置与不敏感默认值
├── internal/
│   ├── conf/                         # conf.proto、conf.pb.go、doc.go、validate.go、helpers.go
│   ├── server/                       # server.go + http.go 或 grpc.go
│   ├── service/                      # service.go + 每个 RPC service 一个文件
│   ├── biz/                          # biz.go + 每个用例一个文件
│   └── data/                         # data.go + 每个适配目标一个文件
├── migrations/                       # 只有 gRPC 领域服务（service / admin）
└── sqlc.yaml                         # 只有使用 sqlc 的 gRPC 领域服务（service / admin）
```

各层职责、`ProviderSet` 与命名约束见 [`coding.md`](../agents/rules/coding.md) §1.3、§1.4；
应用单元由 kratos-kit 生成，命令约束见 `coding.md` §1.6。

### 3.3 契约目录

```
api/
└── <svc>/
    └── v1/
        ├── <resource>.proto
        ├── <resource>.pb.go
        ├── <resource>_grpc.pb.go
        ├── <resource>_http.pb.go        # 只有接入层
        └── error_reason.proto / .pb.go  # 客户端分支业务 reason（按需登记）
```

`api` 是唯一对外契约模块，目录只放 `v1` 的 proto 与生成的 Go；生成的 TS 落
`clients/packages/types/src/gen`，OpenAPI 落 `docs/openapi/openapi.yaml`。
契约约束见 [`coding.md`](../agents/rules/coding.md) §2。

## 4 请求链路与依赖

### 4.1 入站链路与分层职责

- **接入层（HTTP）**：请求 → `internal/server` 中间件链（recovery、validation、鉴权/scope 等）→ 生成的 HTTP handler
  → `internal/service` 协议转换 → `internal/biz` 用例 → `internal/data` 的出站适配器 → 下游 gRPC；
  响应按 `service` → 生成 handler 返回。
- **领域服务（gRPC，`service` / `admin`）**：请求 → 中间件链 → 生成 gRPC handler → `internal/service` → `internal/biz`
  → `internal/data`（仓储/外部端口）→ PostgreSQL 或外部依赖。

中间件只挂横切关注点；顺序以 `kratos-kit app new` 生成的骨架为准（核心固定 `recovery` → `validation`，
组件中间件按骨架预留槽位插入）。权限点按传输 operation 登记在接入层。

分层职责落点：

- `cmd/main.go` 是唯一组合根：读取并校验配置、`wireApp`、`app.Run`。
- `internal/conf` 只描述启动配置：proto 定结构，`conf.pb.go` 生成物，`validate.go` 调 protovalidate，
  `helpers.go` 只做时长等字段解析。
- `internal/server` 只放入站传输与健康检查，不放任何出站 client。
- `internal/service` 只实现生成传输接口：协议转换、调用 `biz`、原样返回错误。
- `internal/biz` 放用例与纯逻辑，以及端口接口；不依赖传输与存储实现。
- `internal/data` 放数据访问与外部服务出站（接入层的拆分见 `coding.md` §1.3）。

### 4.2 依赖方向

依赖只允许自上而下：`cmd` 只依赖配置与各层 `ProviderSet`；`server` 依赖 `service` 与生成代码；
`service` 依赖 `biz`；`biz` 不依赖 `server`/`service`/`data`；`data` 依赖 `biz` 与其基础设施适配器。
完整允许/禁止矩阵与 `pkg` 边界见 [`coding.md`](../agents/rules/coding.md) §1.2，
边界由 `depguard` 与 `script/boundary-check.sh` 保持。

### 4.3 接入层 `data` 的形态

接入层的 `internal/data` 是**出站依赖层**，不是仓储层：按下游 RPC service 拆适配器，配套连接由适配器持有、
`Data` 统一组装与关闭。拆分、命名、装配与错误转换约束见 [`coding.md`](../agents/rules/coding.md) §1.3。

### 4.4 错误归属

`biz` 定义并返回对外错误；错误守卫随源文件定义在文件顶部，跨层共享的业务守卫由 `biz` 定义、其他层复用；`data`
翻译已知基础设施错误或原样上抛，不造业务 reason；`service` 只做协议转换并原样返回；接入层中间件处理参数校验、
鉴权、scope、限流等横切错误，BFF 对下游错误原样透传。只有客户端会按 reason 分支的业务拒绝登记
`error_reason.proto`，其余错误使用守卫内的稳定字面量。错误守卫、reason 登记与状态码规则见
[`coding.md`](../agents/rules/coding.md) §2.2。

## 5 契约与 API

API 采用 proto-first 设计：先写 `api/<svc>/v1/*.proto` 契约，再由生成器产出服务端、客户端、HTTP 与前端类型。
契约拆分、HTTP 映射、字段与校验规则见 [`coding.md`](../agents/rules/coding.md) §2.1。

### 5.1 生成链路

| 输入 | 配置 | 产物 | 说明 |
| --- | --- | --- | --- |
| `api/**/*.proto` | `buf.gen.yaml` | Go / gRPC / HTTP 生成代码 | `buf.yaml` 负责 lint 与 breaking |
| `app/**/internal/conf/conf.proto` | `buf.gen.config.yaml` | `conf.pb.go` | 启动配置结构 |
| 接入层 `api/<svc>/v1/*.proto` | `buf.gen.client.yaml` + `--path` | `clients/packages/types/src/gen`、`docs/openapi/openapi.yaml` | 只暴露接入层契约 |
| `sqlc.yaml` + queries + migrations | sqlc | `internal/data` 生成代码 | 仅使用 sqlc 的领域服务 |
| 各层 `ProviderSet` | wire | `wire_gen.go` | 组合根装配 |

`make gen` 按 proto（API → app 配置 → 客户端）→ sqlc → wire 的顺序编排。校验规则以 `buf.validate` CEL 写在
proto 中，运行时由 protovalidate 执行，不生成 `Validate()`。

### 5.2 错误模型

对外错误使用 Kratos `errors` 模型（`*errors.Error`）：`reason` 是客户端分支依据，`code` 对应 HTTP 状态，`message`
是随服务发布的中文文案。每层源文件在文件顶部用错误守卫定义对外错误（如
`var ErrStoreNotFound = errors.NotFound(...)`），调用点返回守卫或用 `WithCause` 保留根因；客户端会按 reason
分支的业务拒绝登记在应用自己的 `error_reason.proto`，其余传输/内部 reason 使用守卫内的稳定字面量，不要求全部进
enum——前者是跨服务稳定契约，后者是服务实现细节。详细规则见
[`coding.md`](../agents/rules/coding.md) §2.2。

### 5.3 鉴权、幂等与开放接口

鉴权与请求头、幂等与重试、分页/过滤/导出/上传、限流、服务间与回调、版本兼容与开放接口的设计落点和规则
见 [`coding.md`](../agents/rules/coding.md) §2.3–§2.9：对外契约只有 `v1` 且只增不破，服务间只走 gRPC，
第三方回调走接入层专用未鉴权路由，开放接口 `/open/v1` 与用户令牌隔离。

## 6 配置与启动

启动配置以每个应用的 `internal/conf/conf.proto` 为中心：`Bootstrap` 承载 `server`、`data`/`clients` 等段；
`conf.pb.go` 由 `buf.gen.config.yaml` 生成，`validate.go` 调 protovalidate，`helpers.go` 解析时长等字段。
默认值留在 `configs/config.yaml`；密钥、DSN、下游地址通过 `${KEY:default}` 从环境变量落入嵌套字段。

环境变量源使用 `env.NewSource("<EnvPrefix>_")`：去掉前缀与可选下划线后的 key 对应配置里的 `${KEY:default}`，
真实环境变量为 `<EnvPrefix>_<KEY>`。启动流程为：读取并校验配置 → `wireApp` 装配各层 `ProviderSet` → `app.Run`。
数据组件按需扩展 `Data` / `Clients` 配置结构（由 kratos-kit 组件安装完成），不做“已安装但禁用”的开关。
配置约束见 [`coding.md`](../agents/rules/coding.md) §3；本地环境文件与 CI 环境见
[`project-management.md`](./project-management.md) §3。

## 7 数据、持久化与迁移

- PostgreSQL 是数据权威；接入层不直连数据库、不跑迁移，gRPC 领域服务（`service` / `admin`）通过 `internal/data` 访问数据。
- 领域服务（`service` / `admin`）使用 pgx + sqlc：读/CRUD 由 sqlc 生成，写路径手写并检查影响行数；事务通过 `Tx` 暴露。
- schema 唯一源是 `migrations/` 下的 goose 迁移；迁移是独立发布步骤，不随应用进程自动执行。
- Redis 只作为单层缓存，存可丢数据；领域事件使用 RocketMQ + PG outbox，至少一次投递；
  定时任务用 PG 租约在本服务内执行，不引入独立调度服务。
- 选型与禁止项见 [`coding.md`](../agents/rules/coding.md) §1.5；测试约束见 [`coding.md`](../agents/rules/coding.md) §4。

## 8 技术栈与不引入

### 8.1 默认技术栈

| 关注点 | 选型 | 职责 |
| --- | --- | --- |
| 语言与模块 | Go；全仓单 `go.mod` | 后端全部单元 |
| 应用框架 | Kratos（v3 线） | 生命周期、配置、传输、中间件、错误模型 |
| 依赖注入 | `google/wire` | 组合根与 `ProviderSet` |
| 契约 | Protocol Buffers；buf 做 lint/breaking | proto-first，服务间 gRPC |
| 契约生成 | `protoc-gen-go` / `-go-grpc` / `-go-http`、`protoc-gen-es`、`protoc-gen-openapi` | Go/gRPC/HTTP/TS/OpenAPI |
| 校验 | protovalidate + `buf.validate` CEL | 请求与启动配置的运行时校验，不生成 `Validate()` |
| 数据访问 | PostgreSQL + pgx + sqlc（或其他经确认方式） | 读/CRUD 生成，写路径手写并检查影响行数 |
| schema 与迁移 | goose | schema 唯一源；迁移是独立发布步骤 |
| 缓存 | Redis 单层 | 只放可丢数据 |
| 事件 | RocketMQ + PG outbox | 领域事件，至少一次 |
| 前端 | TypeScript / Taro / pnpm workspace；Android 用 Kotlin + Gradle | 端侧与共享类型 |
| 构建 | 后端 `make`；TS 侧 pnpm workspace；Android 侧 Gradle | 三套构建并存；CI 按改动路径过滤 |
| 运行 | Docker Compose + nginx；PG/Redis/MQ 云托管 | 同城 2 AZ、应用双活、库单主 |
| 观测 | Prometheus + Grafana + Loki + Alertmanager | 自建一套，独立 compose project |
| CI | GitHub Actions | 调用 Makefile 目标 |

### 8.2 明确不引入

| 不引入 | 理由 |
| --- | --- |
| API 网关产品 | nginx + Go 接入层已覆盖路由、鉴权前置与灰度 |
| PG 行级安全（RLS） | 连接池与批量任务的会话变量难控；用 Repo 签名 + 测试 |
| 独立调度服务 | 定时任务用 PG 租约在本服务内执行 |
| casbin 等策略引擎 | 固定角色 + 操作级权限点已够；策略文件会成为第二事实源 |
| 第三方分析 SDK / Sentry | 埋点与客户端错误复用自建通道 |
| 生成的 DAO / handler / 校验代码（已选定的 sqlc 生成物除外） | 写路径与视图裁剪必须可读可评审；校验规则在 proto 运行时执行 |
| 每服务独立 `go.mod` / `go.work` | 版本漂移与跨单元重构成本在单人维护下不可接受 |
| 多级缓存（进程内业务缓存） | 业务数据不进进程内缓存；只保留 Redis 一层 |

选型调整属于难以回退的决策，按 [`project-management.md`](./project-management.md) §6 记录 ADR，并同步更新
[`coding.md`](../agents/rules/coding.md) §1.5。

## 9 部署与观测

- 构建产物落 `_output/bin`，由根 `Makefile` 统一编排；应用镜像与 Compose 片段由 kratos-kit 生成到
  `deploy/docker/<name>.Dockerfile` 与 `deploy/compose/services/<name>.yml`。
- 本地依赖（PostgreSQL、Redis 等）由 `deploy/compose/docker-compose.dev.yml` 提供；测试与迁移通过
  `script/deploy.sh` 加载 `.env.<env>` 后执行，详见 [`project-management.md`](./project-management.md) §3。
- 运行形态为 Docker Compose + nginx，生产 PG/Redis/MQ 使用云托管；应用同城 2 AZ 部署、库单主。
- gRPC 领域服务（`service` / `admin`）暴露 gRPC health，接入层暴露 `/healthz`；观测自建 Prometheus + Grafana + Loki + Alertmanager，
  独立 compose project 部署。
- CI 由 `.github/workflows/ci.yml` 调用 `make ci` 与 `make test-integration`；门禁约束见
  [`engineering.md`](../agents/rules/engineering.md) §3。

## 10 演进与决策

- 技术决策的权威顺序与冲突处理见 `AGENTS.md` 全局规则 1；发现冲突时先停下确认，并修约束或骨架模板。
- 应用单元由 kratos-kit 生成，组件由 kratos-kit 安装（约束见 [`coding.md`](../agents/rules/coding.md) §1.6）。
- 难以回退的布局/架构决策记录到 `docs/adr/`；术语变更改 `GLOSSARY.md`；约束变更改
  [`coding.md`](../agents/rules/coding.md) 或 [`engineering.md`](../agents/rules/engineering.md)；文档维护流程见
  [`project-management.md`](./project-management.md) §6。