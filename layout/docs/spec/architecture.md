# 架构设计

本文记录架构当前事实、设计与实现落点；“必须 / 禁止 / 数值策略”的唯一正文在
[`docs/agents/rules/coding.md`](../agents/rules/coding.md) 与
[`docs/agents/rules/engineering.md`](../agents/rules/engineering.md)。代码、Makefile、buf 配置、proto、`go.mod`、
`mise.toml` 是最终事实源；与本文不一致时以事实源为准并回修本文。

**何时读**：新增应用/组件、调整模块边界、改 API 契约或生成链路、改配置/数据访问方案、排查跨层依赖与请求链路。
**何时改**：应用类型与分层职责、目录结构、契约生成链路、配置结构、数据所有权与一致性策略、运行拓扑或技术选型变化时；同步检查受影响的 rules 与 `AGENTS.md` 路由。

## 1 系统概览

Go + Kratos 的 monorepo，全仓一个 Go module。应用按运行形态组织：领域服务分 `app/service/<svc>` 与 `app/admin/<svc>`（只开 gRPC），接入层为 `app/interface/<svc>`（BFF，只暴露 HTTP）；分工见 §2。服务间只走 gRPC，对外契约集中在 `api/<svc>/v1/`；数据权威是 PostgreSQL，Redis 只放可丢数据，RocketMQ 承载领域事件。

```mermaid
flowchart LR
  client[客户端 / 前端] -->|HTTP / OpenAPI| bff[app/interface BFF]
  bff -->|gRPC| svc[gRPC 领域服务 service / admin]
  svc -->|pgx / sqlc| pg[(PostgreSQL)]
  svc -->|缓存| redis[(Redis)]
  svc -->|outbox| mq[(RocketMQ)]
  bff -.->|共享类型| types[clients/packages/types]
```

工程骨架由项目模板生成，应用、契约占位与组件由 kratos-kit 生成（实际产物以 kratos-kit 发布版本为准，尚未生成的部分按本文设计由项目实现）；登记与分工见 [`project-management.md`](./project-management.md) §4。

## 2 应用类型与分工

| 维度 | `app/service/<svc>`、`app/admin/<svc>`（领域服务） | `app/interface/<svc>`（接入层 / BFF） |
| --- | --- | --- |
| 角色 | 业务规则与数据权威 | 端视图、聚合、鉴权前置与协议转换 |
| 入站传输 | 只 gRPC | 只 HTTP/JSON |
| 出站依赖 | PG（pgx/sqlc）、outbox、外部依赖端口 | 下游服务 gRPC client |
| `internal/data` | 仓储、`Tx`、`sqlcgen`、写路径、外部适配器 | 每下游 RPC service 一个适配器 |
| `internal/server` | `grpc.Server`、scope 解析 | `http.Server`、scope 注入 |
| migrations / sqlc | 有 | 无 |
| 契约产物 | 只生成 Go；禁止 HTTP 注解 | 生成 Go/HTTP/OpenAPI/TS |
| 健康检查 | gRPC health | `/healthz` 只回答进程活着 |

领域服务调用其他服务时，下游 client 放在本服务 `internal/data`，不新建 `client` 层。
`admin` 与 `service` 同形态：`--admin` 生成，目录 `app/admin/<svc>`，元数据 `layer = "admin"`；除目录与层名外，模板、端口、组件与生成流程都与 `service` 一致，仅职责与数据权限不同（见 `GLOSSARY.md`）。

## 3 目录组织

### 3.1 根目录

代码在 `api/`（§3.3）、`app/`（§3.2）、`pkg/`（跨服务机制）与 `clients/`（前端与共享 TS）；`deploy/` 放 Compose 与 Docker 定义，`_output/` 是不提交的构建产物。`Makefile`、`script/`、buf 配置、`docs/`、CI 与工具版本文件由项目模板提供，维护约定见 `project-management.md`。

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
        └── error_reason.proto / .pb.go  # 业务 reason enum（按需）
```

`api` 只放 `v1` proto 与生成的 Go；TS 落 `clients/packages/types/src/gen`，OpenAPI 落 `docs/openapi/openapi.yaml`。契约约束见 [`coding.md`](../agents/rules/coding.md) §2。

## 4 请求链路与依赖

### 4.1 入站链路与分层职责

- **接入层（HTTP）**：请求 → `internal/server` 中间件链（recovery、validation、鉴权/scope 等）→ 生成的 HTTP handler
  → `internal/service` 协议转换 → `internal/biz` 用例 → `internal/data` 出站适配器 → 下游 gRPC；响应按 `service` → 生成 handler 返回。
- **领域服务（gRPC，`service` / `admin`）**：请求 → 中间件链 → 生成 gRPC handler → `internal/service` → `internal/biz` → `internal/data`（仓储/外部端口）→ PostgreSQL 或外部依赖。

中间件只挂横切关注点，顺序以 `kratos-kit app new` 生成的骨架为准（核心固定 `recovery` → `validation`，组件按预留槽位插入）；权限点按 operation 登记在接入层（`coding.md` §2.3）。各层职责与实现落点见 `coding.md` §1.3，配置见 §6，数据见 §7。

### 4.2 依赖方向

依赖自上而下：`cmd` 依赖配置与各层 `ProviderSet`，`server` 依赖 `service`，`service` 依赖 `biz`，`data` 依赖 `biz` 实现端口；`biz` 不依赖传输与存储实现。允许/禁止清单、第三方库分层职责与检查工具见 [`coding.md`](../agents/rules/coding.md) §1.2。

### 4.3 接入层 `data` 的形态

接入层 `internal/data` 是出站依赖层，不是仓储层：按下游 RPC service 拆适配器，`Data` 统一组装与关闭；
约束见 [`coding.md`](../agents/rules/coding.md) §1.3。

## 5 契约与 API

API 采用 proto-first：先写 `api/<svc>/v1/*.proto`，再生成服务端、客户端、HTTP 与前端类型；契约规则见 [`coding.md`](../agents/rules/coding.md) §2。

### 5.1 生成链路

| 输入 | 配置 | 产物 | 说明 |
| --- | --- | --- | --- |
| `api/**/*.proto` | `buf.gen.yaml` | Go / gRPC / HTTP 生成代码 | `buf.yaml` 负责 lint 与 breaking |
| `app/**/internal/conf/conf.proto` | `buf.gen.config.yaml` | `conf.pb.go` | 启动配置结构 |
| 接入层 `api/<svc>/v1/*.proto` | `buf.gen.client.yaml` + `--path` | `clients/packages/types/src/gen`、`docs/openapi/openapi.yaml` | 只暴露接入层契约 |
| `sqlc.yaml` + queries + migrations | sqlc | `internal/data` 生成代码 | 仅使用 sqlc 的领域服务 |
| 各层 `ProviderSet` | wire | `wire_gen.go` | 组合根装配 |

`make gen` 按 proto → sqlc → wire 编排（`project-management.md` §4）；校验规则以 `buf.validate` CEL 写在 proto 中，运行时由 protovalidate 执行。

### 5.2 错误模型

对外错误是 Kratos `*errors.Error`，根因保留在 Go 错误链；`error_reason.proto`、各层错误归属与守卫规则见 [`coding.md`](../agents/rules/coding.md) §1.3、§2.2。

### 5.3 鉴权、幂等与开放接口

鉴权与请求头、幂等与重试、分页/过滤/导出/上传、限流、服务间与回调、版本兼容与开放接口的规则见 [`coding.md`](../agents/rules/coding.md) §2.3–§2.9。

## 6 配置与启动

启动配置以每个应用的 `internal/conf/conf.proto` 为中心：`Bootstrap` 承载 `server`、`data`/`clients` 等段；`conf.pb.go` 由 `buf.gen.config.yaml` 生成，默认值留在 `configs/config.yaml`，密钥/DSN/下游地址经 `${KEY:default}` 从环境变量注入。环境变量源 `env.NewSource("<EnvPrefix>_")` 去掉前缀与可选下划线后的 key 即 `${KEY:default}` 中的 key（下划线不转点），真实变量为 `<EnvPrefix>_<KEY>`。数据组件按需扩展 `Data`/`Clients`，不提供“已安装但禁用”开关。

启动流程：读取并校验配置 → `wireApp` 装配各层 `ProviderSet` → `app.Run`。配置约束见 [`coding.md`](../agents/rules/coding.md) §3；环境文件与 CI 环境见 [`project-management.md`](./project-management.md) §3。

## 7 数据、持久化与迁移

- PostgreSQL 是数据权威；接入层不直连数据库、不跑迁移，领域服务（`service` / `admin`）经 `internal/data` 访问数据。
- 领域服务使用 pgx + sqlc：读/CRUD 由 sqlc 生成，写路径手写并检查影响行数，事务经 `Tx` 暴露；schema 唯一源是 `migrations/` 的 goose 迁移，独立发布、不随应用进程执行。
- Redis 只作单层可丢缓存；领域事件走 RocketMQ + PG outbox，至少一次投递；定时任务用 PG 租约在本服务内执行，不引入独立调度服务。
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
| 校验 | protovalidate + `buf.validate` CEL | 请求与启动配置的运行时校验 |
| 数据访问 | PostgreSQL + pgx + sqlc（或其他经确认方式） | 读/CRUD 生成，写路径手写并检查影响行数 |
| schema 与迁移 | goose | schema 唯一源；迁移是独立发布步骤 |
| 缓存 | Redis 单层 | 只放可丢数据 |
| 事件 | RocketMQ + PG outbox | 领域事件，至少一次 |
| 前端 | TypeScript / Taro / pnpm workspace；Android 用 Kotlin + Gradle | 端侧与共享类型 |
| 构建 | 后端 `make`；TS 侧 pnpm workspace；Android 侧 Gradle | 三套构建并存；CI 按改动路径过滤 |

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

- 构建产物落 `_output/bin`，由根 `Makefile` 编排；应用镜像与 Compose 片段由 kratos-kit 生成到 `deploy/docker/<name>.Dockerfile` 与 `deploy/compose/services/<name>.yml`；本地依赖、测试与迁移见 `deploy/compose/docker-compose.dev.yml` 与 `project-management.md` §3。
- 运行形态为 Docker Compose + nginx；生产 PG/Redis/MQ 云托管，应用同城 2 AZ、库单主。
- 观测自建 Prometheus + Grafana + Loki + Alertmanager，独立 compose project 部署。