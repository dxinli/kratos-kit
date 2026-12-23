# 架构设计

本文记录架构当前事实、设计与实现落点；规范性要求的唯一正文在
[`docs/agents/rules/coding.md`](../agents/rules/coding.md)、
[`docs/agents/rules/engineering.md`](../agents/rules/engineering.md) 与
[`docs/agents/rules/adr.md`](../agents/rules/adr.md)。代码、Makefile、buf 配置、proto、`go.mod`、
`mise.toml` 是最终事实源；与本文不一致时以事实源为准并回修本文。

**何时读**：新增应用/组件、调整模块边界、改 API 契约或生成链路、改配置/数据访问方案、排查跨层依赖与请求链路。
**何时改**：应用类型与分层职责、目录结构、契约生成流程、配置结构、数据所有权与一致性策略、运行拓扑或技术选型变化时；同步检查受影响的 rules 与 `AGENTS.md` 路由。

## 1 系统概览

Go + Kratos v3 的 monorepo，全仓一个 Go module。应用按运行形态组织：领域服务分 `app/service/<svc>` 与 `app/admin/<svc>`（只开 gRPC），接入层为 `app/interface/<svc>`（BFF，只暴露 HTTP）；分工见 §2。服务间只走 gRPC，对外契约集中在 `api/<svc>/v1/`。具体存储、消息、缓存与外部依赖由项目所选组件及项目补充规格定义。

## 2 应用类型与分工

| 维度 | `app/service/<svc>`、`app/admin/<svc>`（领域服务） | `app/interface/<svc>`（接入层 / BFF） |
| --- | --- | --- |
| 角色 | 业务规则与数据权威 | 端视图、聚合、鉴权前置与协议转换 |
| 入站传输 | 只 gRPC | 只 HTTP/JSON |
| 出站依赖 | 经 `biz` 定义的端口与已安装数据组件访问外部依赖 | 经 gRPC 客户端契约调用下游服务 |
| `internal/data` | 仓储、事务与外部端口实现 | 每下游 RPC service 一个适配器 |
| `internal/server` | gRPC server、中间件链 | HTTP server、中间件链与健康检查 |
| API 契约生成物 | Go 契约，不含 HTTP 映射 | Go/HTTP 契约及前端/OpenAPI 产物 |
| 健康检查 | gRPC health | `/healthz` 只回答进程活着 |

领域服务的出站依赖（含调用其他服务时的下游客户端）归本服务 `internal/data`，不另外新建 client 层；依赖边界见 [`coding.md`](../agents/rules/coding.md) §1.2–§1.3。
`admin` 与 `service` 同形态：目录 `app/admin/<svc>`，元数据 `layer = "admin"`；除目录与层名外，骨架、端口、组件与生成流程都与 `service` 一致，差异在职责与数据访问范围。定义见 [`GLOSSARY.md`](../../GLOSSARY.md)「领域服务」「接入层（BFF）」，元数据登记见 [`project-management.md`](./project-management.md) §4.2。

## 3 目录组织

### 3.1 根目录

代码在 `api/`（§3.3）、`app/`（§3.2）、`pkg/`（跨服务机制）与 `clients/`（前端与共享 TS）；`deploy/` 放 Compose 与 Docker 定义，`_output/` 是不提交的构建产物。根目录同时放置 `Makefile`、`script/`、buf 配置、`docs/`、CI 与工具版本文件，维护约定见 [`project-management.md`](./project-management.md)。

### 3.2 应用单元

```
app/<layer>/<svc>/
├── Makefile                          # 只 include ../../../Makefile.svc
├── cmd/
│   ├── main.go                       # 进程启动与生命周期装配
│   ├── wire.go                       # 聚合 ProviderSet
│   └── wire_gen.go                   # 生成物
├── configs/config.yaml               # 启动配置与不敏感默认值
└── internal/
    ├── conf/                         # 启动配置 proto 及生成物、doc/validate/helpers
    ├── server/                       # server.go、validation.go、http.go 或 grpc.go
    ├── service/                      # service.go + 每个 RPC service 一个文件
    ├── biz/                          # biz.go + 每个用例一个文件
    └── data/                         # data.go + 组件或适配目标文件
```

各层职责、`ProviderSet` 与命名约束见 [`coding.md`](../agents/rules/coding.md) §1.3、§1.4；
应用单元命令约束见 [`coding.md`](../agents/rules/coding.md) §1.6。

### 3.3 契约目录

```
api/
└── <svc>/
    └── v1/
        ├── <resource>.proto
        ├── <resource>.pb.go
        ├── <resource>_grpc.pb.go
        ├── <resource>_http.pb.go        # 接入层 HTTP 映射
        └── error_reason.proto / .pb.go  # 业务 reason enum
```

`api` 只放 `v1` proto 与生成的 Go；安装客户端契约组件（`client-contract`）后，接入层契约生成 TS 到 `clients/packages/types/src/gen`、OpenAPI 到 `docs/openapi/openapi.yaml`。API 契约与生成约束见 [`coding.md`](../agents/rules/coding.md) §2。

## 4 请求链路与依赖

### 4.1 入站链路与分层职责

- **接入层（HTTP）**：请求 → `internal/server` 中间件链（`recovery` 在首、`validation` 在末，组件可向中间件槽位追加）→ 生成的 HTTP handler
  → `internal/service` 协议转换 → `internal/biz` 用例 → `internal/data` 下游适配器 → 下游 gRPC；响应按 `service` → 生成 handler 返回。
- **领域服务（gRPC，`service` / `admin`）**：请求 → 同一套中间件骨架 → 生成 gRPC handler → `internal/service` → `internal/biz` → `internal/data`（仓储与外部端口）→ 外部依赖。

中间件链承载横切关注点，骨架固定 `recovery` 在首位、`validation` 在末位，其余中间件由组件在预留槽位插入。业务策略与错误声明规则见 `docs/agents/rules/` 中当前生效的规则文档，术语见 [`GLOSSARY.md`](../../GLOSSARY.md)。各层职责与实现落点见 `coding.md` §1.3，配置见 §6。

### 4.2 依赖方向

模块依赖方向为：`cmd` 依赖配置与各层 `ProviderSet`，`server` 依赖 `service`，`service` 依赖 `biz`，`data` 依赖 `biz` 定义的端口；`biz` 不依赖传输与存储实现。依赖边界、第三方库分层职责与检查方式见 [`coding.md`](../agents/rules/coding.md) §1.2。

### 4.3 接入层 `data` 的形态

接入层 `internal/data` 是下游适配层，不承担业务仓储；适配器按下游 RPC service 拆分，由 `Data` 统一组装与关闭。适配器粒度、连接生命周期与装配约束见当前生效的规则文档。

## 5 契约与 API

API 契约以 `api/<svc>/v1/*.proto` 为源，服务端、客户端、HTTP 与前端类型由生成流程产出；契约与生成约束见 [`coding.md`](../agents/rules/coding.md) §2。

### 5.1 生成流程

| 输入 | 配置 | 产物 | 说明 |
| --- | --- | --- | --- |
| `api/**/*.proto` | `buf.gen.yaml` | Go / gRPC / HTTP 生成代码 | `buf.yaml` 负责 lint 与 breaking |
| `app/**/internal/conf/*.proto` | `buf.gen.config.yaml` | 启动配置 `conf*.pb.go` | 配置结构与校验 proto |
| 接入层 `api/<svc>/v1/*.proto`（安装 `client-contract` 时） | 组件生成的模板 + `--path` | `clients/packages/types/src/gen`、`docs/openapi/openapi.yaml` | 只暴露接入层契约 |
| 各类数据与代码生成器 | 对应配置文件 | 组件声明的生成物 | 按组件与规则文档约定 |
| 各层 `ProviderSet` | wire | `wire_gen.go` | 注入图装配 |

`make gen` 按 proto/配置 → 组件生成器 → wire 编排（见 [`project-management.md`](./project-management.md) §4）。启动配置的校验规则以 `buf.validate` CEL 写在 proto 中，请求校验的规则与入口约束见 `coding.md` §2、§3。

### 5.2 错误模型

对外错误使用 Kratos `*errors.Error`，根因保留在 Go 错误链；`error_reason.proto` 中登记业务 reason。各层错误归属、错误守卫与 `code` 的规则见 [`coding.md`](../agents/rules/coding.md) §1.3、§2.2，术语见 [`GLOSSARY.md`](../../GLOSSARY.md)。

### 5.3 业务策略

鉴权与请求头、幂等与重试、分页/过滤/导出/上传、限流、服务间与回调、版本兼容与开放接口等约束由当前生效的规则文档定义，不在架构文档重复；术语口径以 `GLOSSARY.md` 与生效规则为准。

## 6 配置与启动

启动配置以每个应用的 `internal/conf/conf.proto` 为中心：`Bootstrap` 是 `configs/config.yaml` 的根，配置结构生成到 `conf*.pb.go`。默认值留在 `configs/config.yaml`，密钥、凭据与下游地址由环境变量注入；`configs/config.yaml` 用 `${KEY:default}` 占位符落入嵌套字段，`env.NewSource("<EnvPrefix>_")` 去掉前缀与可选下划线后得到 `${KEY:default}` 中的 key（下划线不转点），真实变量为 `<EnvPrefix>_<KEY>`。组件通过启动校验保证配置有效，不用空值或 nil 表示禁用。

启动流程：读取并校验配置（`config.Load` → `Scan` → `Bootstrap.Validate`）→ `wireApp` 装配各层 `ProviderSet` → `app.Run`。配置约束见 [`coding.md`](../agents/rules/coding.md) §3；环境文件与 CI 环境见 [`project-management.md`](./project-management.md) §3。

## 7 数据与外部依赖

- 业务数据的读写集中在领域服务的 `internal/data`，仓储与外部端口接口由 `biz` 定义；接入层通过 gRPC 契约获取领域数据，不直接访问存储。
- 具体持久化存储、缓存、迁移与消息方案由项目所选组件与生效规则定义，并记录在项目补充规格或 ADR；核心架构要求实现经 `internal/data` 接入、可替换且具备启动配置校验。
- 领域事件、缓存与定时任务同样经 `internal/data` 与 `biz` 端口装配，不绕过分层与边界检查。

## 8 技术栈与基础边界

### 8.1 基础技术栈

| 关注点 | 选型 | 职责 |
| --- | --- | --- |
| 语言与模块 | Go；全仓单 `go.mod` | 后端全部单元 |
| 应用框架 | Kratos（v3 线） | 生命周期、配置、传输、中间件、错误模型 |
| 依赖注入 | `google/wire` | 组合根与 `ProviderSet` |
| 契约 | Protocol Buffers；buf 做 lint/breaking | proto-first，服务间 gRPC |
| 契约生成 | 核心 `protoc-gen-go` / `-go-grpc` / `-go-http`；客户端契约组件按安装提供 `protoc-gen-es` / `protoc-gen-openapi` | Go/gRPC/HTTP/TS/OpenAPI |
| 校验 | protovalidate + `buf.validate` CEL | 请求与启动配置的运行时校验 |
| 前端 | TypeScript / pnpm；安装客户端契约组件后共享类型在 `clients/packages/types` | 端侧与共享类型，端侧框架由项目补充 |
| 构建 | 后端 `make`；TS 依赖用 pnpm | 后端目标由根 `Makefile` 编排，端侧构建由项目补充 |

### 8.2 基础边界

| 不引入 | 理由 |
| --- | --- |
| 每服务独立 `go.mod` / `go.work` | 避免每服务版本漂移与跨单元重构成本 |
| 生成的 DAO / handler / 校验代码（已选定的数据生成组件产物除外） | 写路径与视图裁剪保留手写，便于评审；校验在 proto 运行时执行 |

选型调整按 `AGENTS.md` 的文档变更顺序处理；难以回退的决策记录到 [`docs/adr/`](../adr/)，规范性约束见 [`coding.md`](../agents/rules/coding.md) §1.5。

## 9 部署与观测

- 构建产物落 `_output/bin`，由根 `Makefile` 编排；应用镜像与 Compose 片段位于 `deploy/docker/<name>.Dockerfile` 与 `deploy/compose/services/<name>.yml`；本地依赖入口为 `deploy/compose/docker-compose.dev.yml`，具体服务由已安装组件生成到 `deploy/compose/dev/*`，迁移与集成测试入口见 [`project-management.md`](./project-management.md) §2.1、§2.3。
- 生产运行拓扑与具体观测栈由项目补充规格或 ADR 定义，核心架构只固化本地骨架入口与部署文件位置。
