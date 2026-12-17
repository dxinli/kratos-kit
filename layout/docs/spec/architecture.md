# 架构设计基线

本文是生成项目的默认架构设计基线：描述系统由哪些部分组成、各部分如何协作、当前实现的落点与关键理由。
这里只写“是什么 / 为什么 / 在哪里”；“必须 / 禁止 / 数值策略”的唯一正文在
[`docs/agents/rules/coding.md`](../agents/rules/coding.md)（编码与契约）与
[`docs/agents/rules/engineering.md`](../agents/rules/engineering.md)（工程与协作）。
代码、Makefile、buf 配置、proto、`go.mod`、`mise.toml` 等是最终事实源；本文与事实源不一致时以事实源为准并回修本文。

**何时读**：规划新增应用/组件、调整模块边界、改 API 契约与生成链路、改配置或数据访问方案、排查跨层依赖与请求链路时。
**何时改**：应用类型与分层职责、目录结构、契约生成链路、配置结构、数据所有权与一致性策略、运行拓扑或技术选型发生变化时；同步检查受影响的 rules 与 `AGENTS.md` 路由。

> **基线说明**：这是脚手架面向项目的默认架构基线，包含当前已生成骨架与随 kratos-kit 发布的组件，
> 也包含项目按此基线落地的约定（如事件、开放接口、观测）。当前 `app new` / `app component add`
> 实际生成的内容以 kratos-kit 发布版本为准；尚未由 kratos-kit 生成的部分由项目按需实现，不应视为脚手架已内置。

## 1 系统概览

Go + Kratos 的 monorepo 工程，全仓一个 Go module。系统由两类应用单元组成：

- `app/service/<svc>`：领域服务，只开 gRPC，持有业务规则与数据权威。
- `app/interface/<svc>`：接入层 / BFF，只暴露 HTTP，负责端视图、聚合、鉴权前置与下游协议转换，不直连数据库。

服务之间只走 gRPC；对外契约集中在 `api/<svc>/v1/`；后端数据权威是 PostgreSQL，Redis 只放可丢数据，
RocketMQ 承载领域事件。

```mermaid
flowchart LR
  client[客户端 / 前端] -->|HTTP / OpenAPI| bff[app/interface BFF]
  bff -->|gRPC| svc[app/service 领域服务]
  svc -->|pgx / sqlc| pg[(PostgreSQL)]
  svc -->|缓存| redis[(Redis)]
  svc -->|outbox| mq[(RocketMQ)]
  bff -.->|共享类型| types[clients/packages/types]
```

工程骨架由本 layout 提供；应用骨架、契约占位与组件由 kratos-kit 生成，
模板与组件目录内嵌在 kratos-kit，`project new` 只复制 layout 的工程骨架。项目结构与应用/组件登记见
[`project-management.md`](./project-management.md) 的“生成物与元数据”。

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

接入层可以调多个领域服务做聚合，但不直接连数据库、不跑迁移、不复制业务规则。领域服务需要调用其他服务时，
下游 client 仍放本服务 `internal/data`，与仓储同层；不新建 `client` 层，不在 `service` 里直连。
两类单元都必须保持 Kratos 的 `cmd` + `configs` + `internal/{conf,server,service,biz,data}` 形态。

## 3 目录组织

### 3.1 根目录

| 路径 / 分类 | 放什么 | 备注 |
| --- | --- | --- |
| **入口与术语** | | |
| `AGENTS.md` / `CLAUDE.md` | agent 唯一入口与路由 | 只放全局规则、协作约定与路由 |
| `GLOSSARY.md` | 结构/文档术语与禁用同义词 | 术语唯一口径 |
| **构建与 CI** | | |
| `Makefile` / `Makefile.svc` | 根构建入口 / 单元共享规则 | 编排全部工具 |
| `go.mod` / `go.sum` | 唯一 Go module | 单 module；Go 与 Go 工具版本 |
| `mise.toml` | 生成器与 linter 版本 | mise 工具配置 |
| `.golangci.yml` | lint 与 `depguard` 边界规则 | 规则正文见 `coding.md` §1.2 |
| `script/` | Makefile 规则、检查脚本、部署与环境脚本、工具安装 | 规则正文见 `engineering.md` §1、§2、§4 |
| `.github/workflows/ci.yml` | CI 的 job/step/缓存 | 只调用 `make` 目标 |
| **契约与生成** | | |
| `buf.yaml` / `buf.lock` | proto 模块、lint/breaking、依赖锁 | 模块：`api`、`app` |
| `buf.gen.yaml` / `buf.gen.config.yaml` / `buf.gen.client.yaml` | 三份生成模板 | API / 启动配置 / 客户端 |
| `api/` | 对外契约与生成的 Go | 见 §3.3 |
| **应用代码** | | |
| `app/` | 应用服务 | 见 §3.2、§2 |
| `pkg/` | 跨服务复用的机制代码 | 只放机制，不放业务端口 |
| **前端与部署** | | |
| `clients/` | 前端与共享 TS 包 | 端目录与共享包分开放 |
| `deploy/` | Docker Compose 与单元服务定义 | 本地依赖与服务 |
| **文档** | | |
| `docs/` | 设计基线、约束、决策记录、OpenAPI | `docs/spec/` 设计基线，`docs/agents/rules/` 约束正文，`docs/adr/` 决策记录 |
| **产物** | | |
| `_output/` | 构建产物 | 不提交；`make clean` 清理 |

后端为单 module 结构，只有一个 `go.mod`；根目录新增、删除或改变职责时同步更新本文与 `AGENTS.md` 路由。

### 3.2 应用单元

```
app/<layer>/<svc>/
├── Makefile                          # 只 include ../../../Makefile.svc
├── cmd/
│   ├── main.go                       # 只做启动装配
│   ├── wire.go                       # 只聚合 ProviderSet
│   └── wire_gen.go                   # 生成物，不手改
├── configs/config.yaml               # 只放启动配置结构与不敏感默认值
├── internal/
│   ├── conf/                         # conf.proto、conf.pb.go、doc.go、validate.go、helpers.go
│   ├── server/                       # server.go + http.go 或 grpc.go
│   ├── service/                      # service.go + 每个 RPC service 一个文件
│   ├── biz/                          # biz.go + 每个用例一个文件
│   └── data/                         # data.go + 每个适配目标一个文件
├── migrations/                       # 只有领域服务
└── sqlc.yaml                         # 只有领域服务，且使用 sqlc 作为数据访问框架的 app
```

- `cmd/` 是唯一组合根；`wire.go` 只聚合各层 `ProviderSet` 与 `newApp`，`wire_gen.go` 由 wire 生成。
- 各层职责、`ProviderSet` 与命名约束见 [`coding.md`](../agents/rules/coding.md) §1.3、§1.4。
- 应用单元由 `kratos-kit app new <name> --service|--interface` 生成；不按个人习惯另造布局。

### 3.3 契约目录

```
api/
└── <svc>/
    └── v1/
        ├── <resource>.proto
        ├── <resource>.pb.go
        ├── <resource>_grpc.pb.go
        ├── <resource>_http.pb.go        # 只有接入层
        └── error_reason.proto / .pb.go
```

`api` 是唯一对外契约模块，目录只放 `v1` 的 proto 与生成的 Go；生成的 TS 落
`clients/packages/types/src/gen`，OpenAPI 落 `docs/openapi/openapi.yaml`。各端类型只从
`clients/packages/types` 取。契约拆分、HTTP 映射、错误与校验规则见
[`coding.md`](../agents/rules/coding.md) §2。

## 4 请求链路与依赖

### 4.1 入站链路

- **接入层（HTTP）**：请求 → `internal/server` 中间件链（recovery、validation、鉴权/scope 等）→ 生成的 HTTP handler
  → `internal/service` 协议转换 → `internal/biz` 用例 → `internal/data` 的出站适配器 → 下游 gRPC；
  响应按 `service` → 生成 handler 返回。
- **领域服务（gRPC）**：请求 → 中间件链 → 生成 gRPC handler → `internal/service` → `internal/biz`
  → `internal/data`（仓储/外部端口）→ PostgreSQL 或外部依赖。
- 中间件只挂横切关注点；具体顺序以 `kratos-kit app new` 生成的骨架为准（核心固定 `recovery` → `validation`，
  组件中间件按骨架预留槽位插入）。权限点按传输 operation 登记在接入层，漏声明默认拒绝。

**分层职责落点**：

- `cmd/main.go` 是唯一组合根：读取并校验配置、`wireApp`、`app.Run`，不放业务、查询或路由。
- `internal/conf` 只描述启动配置：proto 定结构，`conf.pb.go` 生成物，`validate.go` 调 protovalidate，
  `helpers.go` 只做时长等字段解析。
- `internal/server` 只放入站传输与健康检查，不放任何出站 client。
- `internal/service` 只实现生成传输接口：协议转换、调用 `biz`、原样返回错误。
- `internal/biz` 放用例与纯逻辑，以及端口接口；不依赖传输与存储实现。
- `internal/data` 放数据访问与外部服务出站；两种应用类型的形态不同，见 §4.3。
- 每层 `ProviderSet` 与构造器同包；新增构造器只改本层 `ProviderSet`，`wire.go` 不动。

### 4.2 依赖方向

依赖只允许自上而下：`cmd` 只依赖配置与各层 `ProviderSet`；`server` 依赖 `service` 与生成代码；
`service` 依赖 `biz`；`biz` 不依赖 `server`/`service`/`data`；`data` 依赖 `biz` 与其基础设施适配器。
跨服务只经 `api/<svc>/v1` 的 gRPC 契约；不读别的服务的库、不 import 兄弟单元的 `internal`；
`pkg/**` 不 import `app/**`。完整的允许/禁止矩阵见 [`coding.md`](../agents/rules/coding.md) §1.2，
边界由 `depguard` 与 `script/boundary-check.sh` 保持。

### 4.3 接入层 `data` 的拆分

接入层的 `internal/data` 是**出站依赖层**，不是仓储层：

- 一个下游 RPC service 一个适配器文件（如 `orders.v1.StoreService` → `store.go`），
  适配器实现与 `toBiz<X>` 转换同文件。
- 每个适配器独占一条 gRPC 连接（对连接有特殊要求的 app 可使用连接池）；连接由适配器持有，
  `Data` 只按依赖顺序组装并统一关闭。新增下游 = 新增文件 + `Data` 加一个字段 + `Close` 加一行。
- `data.go` 只做装配：包注释、`Data`、`NewData`、`Close`、`ProviderSet`。
- 适配器类型不导出，构造器返回 `biz` 接口；不用 `wire.Bind`。
- 两个下游暴露同名 RPC service 时，文件名升级为 `<downstream>_<service>.go`（如 `orders_store.go`），
  类型加下游前缀；无冲突时保持 `<service>.go`。
- 接入层 `data` 不引入数据库驱动或 ORM；下游错误经 `errors.FromError` 处理。

### 4.4 错误归属

- `biz` 定义并返回对外错误；错误构造与 reason 登记按 [`coding.md`](../agents/rules/coding.md) §2.2。
- `data` 只把已知基础设施错误翻译成 `biz` 错误或原样上抛，不造业务 reason。
- `service` 只做协议转换，原样返回错误；不重新分类、不改写 message。
- 接入层中间件处理参数校验、鉴权、scope、限流等横切错误；BFF 对下游错误原样透传
  （reason/code/message 不改写），只有自产拒绝才用接入层 `ErrorReason`；下游传输失败保持 503/504 + 空 reason。
- 启动配置/装配错误可直接返回或终止进程，不参与跨层 `errors.Is`。

## 5 契约与 API

API 采用 proto-first 设计：先写 `api/<svc>/v1/*.proto` 契约，再由生成器产出服务端、客户端、HTTP 与前端类型。
一个 `.proto` 只声明一个 `service`，按资源拆分；纯枚举文件（如 `error_reason.proto`）不声明 `service`。
请求/响应不复用领域内部结构，字段名与 `GLOSSARY.md` 对齐。

### 5.1 生成链路

| 输入 | 配置 | 产物 | 说明 |
| --- | --- | --- | --- |
| `api/**/*.proto` | `buf.gen.yaml` | Go / gRPC / HTTP 生成代码 | `buf.yaml` 负责 lint 与 breaking |
| `app/**/internal/conf/conf.proto` | `buf.gen.config.yaml` | `conf.pb.go` | 启动配置结构 |
| 接入层 `api/<svc>/v1/*.proto` | `buf.gen.client.yaml` + `--path` | `clients/packages/types/src/gen`、`docs/openapi/openapi.yaml` | 只暴露接入层契约 |
| `sqlc.yaml` + queries + migrations | sqlc | `internal/data` 生成代码 | 仅使用 sqlc 的领域服务 |
| 各层 `ProviderSet` | wire | `wire_gen.go` | 组合根装配 |

`make gen` 固定按 proto（API → app 配置 → 客户端）→ sqlc → wire 的顺序编排，生成物入库且不手改；
CI 用生成物漂移检测阻断未同步的改动。校验规则以 `buf.validate` CEL 写在 proto 中，运行时由 protovalidate
执行，不生成 `Validate()`。字段与校验、生成模板的使用约束见 [`coding.md`](../agents/rules/coding.md) §2.1。

### 5.2 错误模型

对外错误只用 Kratos `errors` helper，不出现裸 `errors.New` / `fmt.Errorf`。客户端需要分支的业务 reason
登记在应用自己的 `error_reason.proto` 的 `ErrorReason` enum 中，调用点使用 `ErrorReason_<VALUE>.String()`；
传输/内部 reason 用文件内稳定字面量，不用 `protoc-gen-go-errors`。

`reason` 是客户端分支依据，`code` 是 HTTP 状态，`message` 是随服务发布的中文文案；客户端按 `reason` 分支、
按 `code` 判断可重试性、展示 `message`。enum 值只增不改名、不复用编号，废弃值保留并标 `deprecated`。
具体状态码映射与禁止项见 [`coding.md`](../agents/rules/coding.md) §2.2。

### 5.3 鉴权、请求头与幂等

- **用户与后台入口**：用户令牌走 `Authorization: Bearer <opaque>`；后台由接入层注入签名 `X-Scope`（含过期）
  与 `X-Request-Id`；不同接入层部署单元按调用方隔离。`X-Request-Id` 贯穿接入层 → 服务 → 日志 → outbox → 审计。
- **权限**：每个对外方法在 proto 注释声明权限点，接入层按 operation 登记同一映射，校验只在接入层中间件；
  漏声明默认拒绝，公开端点显式声明。scope 不进入请求体/query，而由服务端从 metadata 解析并作为 Repo 第一参数。
- **幂等**：按调用方分四类——用户写接口用 `idempotency_key`（PG 快照），后台写接口按操作者维度唯一，
  渠道回调用渠道 `transaction_id` 唯一索引，开放接口用 `request_id`。幂等快照只对成功响应落盘；
  重试策略、截止时间、key 格式与并发等待规则见 [`coding.md`](../agents/rules/coding.md) §2.4。
- **分页、过滤、导出与上传**：列表用 keyset 分页（`page_token` + `page_size`）；过滤/排序字段走白名单；
  超阈值导出走异步任务；批量写逐项返回结果；文件上传走预签名直传 + `commit` 登记。阈值与限制见
  [`coding.md`](../agents/rules/coding.md) §2.5、§2.6。
- **服务间、回调与开放接口**：服务间只走 gRPC，服务层不暴露 HTTP，`google.api.http` 只在接入层 proto；
  第三方回调走 `/callback/<channel>` 或接入层专用未鉴权路由；开放接口独立 `/open/v1` 前缀与认证体系，
  与用户令牌完全隔离。边界与认证规则见 [`coding.md`](../agents/rules/coding.md) §2.7、§2.9。
- **版本**：只有 `v1`，只增不破；废弃走 proto `deprecated` 并保留至少一个发布周期，后端先行、前端滞后，
  禁止同窗口发布破坏性变更。细则见 [`coding.md`](../agents/rules/coding.md) §2.8。

## 6 配置与启动

启动配置以每个应用的 `internal/conf/conf.proto` 为中心：`Bootstrap` 承载 `server`、`data`/`clients` 等段；
结构由 `buf.gen.config.yaml` 生成 `conf.pb.go`，手写 `validate.go`（`Validate()` 调 protovalidate）与
`helpers.go`（时长等字段解析）。proto 只描述结构，默认值留在 `configs/config.yaml`；密钥、DSN、下游地址走环境变量，
通过 `${KEY:default}` 占位符落入嵌套字段。

应用启动时由 Kratos `config` 从 `configs/config.yaml` + 环境变量读一次，环境变量源使用
`env.NewSource("<EnvPrefix>_")`；去掉前缀与可选下划线后的 key 对应配置里的 `${KEY:default}`，真实环境变量为
`<EnvPrefix>_<KEY>`。`Bootstrap.Validate()` 在 wire 之前校验必填与约束，生成代码直接使用校验后的配置。

启动流程为：读取并校验配置 → `wireApp` 装配各层 `ProviderSet` → `app.Run`。运行期错误一律返回；
只有启动期失败（配置读取/校验、装配、启动）可以终止进程。数据组件按需扩展 `Data` / `Clients` 配置结构
（由 kratos-kit 组件安装完成），不做“已安装但禁用”的开关。完整约束见
[`coding.md`](../agents/rules/coding.md) §3；本地环境文件与 CI 环境见
[`project-management.md`](./project-management.md) §3。

## 7 数据、持久化与迁移

- PostgreSQL 是数据权威；接入层不直连数据库、不跑迁移，领域服务通过 `internal/data` 访问数据。
- 领域服务使用 pgx + sqlc：读/CRUD 由 sqlc 生成，写路径手写并检查影响行数；事务通过 `Tx` 暴露。
  表实现与 `data.go` 同包，避免跨包循环。
- schema 唯一源是 `migrations/` 下的 goose 迁移；迁移是独立发布步骤，不随应用进程自动执行。
- Redis 只作为单层缓存，存可丢数据，不存会造成资损的数据；业务数据不进进程内缓存。
- 领域事件使用 RocketMQ + PG outbox，至少一次投递；定时任务用 PG 租约在本服务内执行，不引入独立调度服务。
- 数据访问的选型与禁止项见 [`coding.md`](../agents/rules/coding.md) §1.5；测试约束见 [`coding.md`](../agents/rules/coding.md) §4。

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
| 缓存 | Redis 单层 | 只放可丢数据；不存会造成资损的数据 |
| 事件 | RocketMQ + PG outbox | 领域事件，至少一次；不引调度服务 |
| 前端 | TypeScript / Taro / pnpm workspace；Android 用 Kotlin + Gradle | 端侧与共享类型 |
| 构建 | 后端 `make`；TS 侧 pnpm workspace；Android 侧 Gradle | 三套构建并存；CI 按改动路径过滤 |
| 运行 | Docker Compose + nginx；PG/Redis/MQ 云托管 | 同城 2 AZ、应用双活、库单主 |
| 观测 | Prometheus + Grafana + Loki + Alertmanager | 自建一套，独立 compose project |
| CI | GitHub Actions | 命令与版本不在 YAML 复制 |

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
- 领域服务暴露 gRPC health，接入层暴露 `/healthz`；观测自建 Prometheus + Grafana + Loki + Alertmanager，
  独立 compose project 部署。
- CI 由 `.github/workflows/ci.yml` 调用 `make ci` 与 `make test-integration`；门禁约束见
  [`engineering.md`](../agents/rules/engineering.md) §3。

## 10 演进与决策

- 技术决策以 Kratos 官方文档（<https://go-kratos.dev/>）与官方 `kratos-layout`（<https://github.com/go-kratos/kratos-layout>）
  为第一权威；官方与仓库文档冲突时不得在单个单元自行裁决，先修约束或骨架模板。
- 新增应用单元先判类型：业务规则与数据权威 → `app/service/<svc>`；端视图、聚合、鉴权前置 → `app/interface/<svc>`。
  非示例应用类型需查阅 Kratos 官方文档并做一次最佳实践调研。
- 新增共享机制放 `pkg/`，并确认 `pkg` 不 import `app`；新增外部依赖端口放使用它的服务 `data`。
- 应用骨架由 `kratos-kit app new` 生成，组件由 `kratos-kit app component add` 安装；不按个人习惯另造布局。
- 难以回退的布局/架构决策记录到 `docs/adr/`；术语变更改 `GLOSSARY.md`；约束变更改
  [`coding.md`](../agents/rules/coding.md) 或 [`engineering.md`](../agents/rules/engineering.md)；文档维护流程见
  [`project-management.md`](./project-management.md) §6。
