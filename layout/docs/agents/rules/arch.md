# 技术架构规范

## 简介

一句话：**Go + Kratos 的 monorepo 工程规范，BFF 只暴露 HTTP、领域服务只开 gRPC，服务之间只走 gRPC；新增 app 时根据类型在具体 app 添加，api 为 app 接口契约**。

- **app 类型**：`interface`（BFF）与 `service`（领域服务）；更多应用类型以 Kratos 官方文档为准，[`更多类型`](https://go-kratos.dev/zh-cn/blog/kratos/go-project-layout/#%E5%BA%94%E7%94%A8%E7%B1%BB%E5%9E%8B)。
- **项目管理**：Makefile 编排全部工具（[`makefile.md`](./makefile.md)）。
- **工具链**：版本由 `go.mod` / `mise.toml` / `package.json` 管理（[`tools.md`](./tools.md)）。
- **Test**：测试分层与命令见 [`test.md`](./test.md)；CI 由 `.github/workflows/ci.yml` 调用 `make ci` 与 `make test-it`。
- **Config**：启动配置由 `internal/conf/conf.proto` 生成（[`configuration.md`](./configuration.md)）。

## 1. 目录组织

### 1.1 根目录

| 路径 / 分类 | 放什么 | 备注 |
| --- | --- | --- |
| **入口与术语** | | |
| `AGENTS.md` / `CLAUDE.md` | agent 唯一入口与路由 | 只放全局规则与路由 |
| `GLOSSARY.md` | 领域术语与禁用同义词 | 术语唯一口径 |
| **构建与 CI** | | |
| `Makefile` / `Makefile.svc` | 根构建入口 / 单元共享规则 | 项目管理编排工具 |
| `go.mod` / `go.sum` | 唯一 Go module | 单 module；Go 与 Go 工具版本 |
| `mise.toml` | 生成器与 linter 版本 | mise 工具配置 |
| `.golangci.yml` | lint 与 `depguard` 边界规则 | 边界规则见 §2.1 |
| `script/` | Makefile 规则、检查脚本、工具安装 | 工具脚本 |
| `.github/workflows/ci.yml` | CI 的 job/step/缓存 | 只调用 `make ci` |
| **契约与生成** | | |
| `buf.yaml` / `buf.lock` | proto 模块、lint/breaking、依赖锁 | 模块：`api`、`app` |
| `buf.gen.yaml` / `buf.gen.config.yaml` | 两份生成模板 | API / 启动配置 |
| `api/` | 对外契约与生成的 Go | 见 §1.3 |
| `tools/` | 代码生成器与脚手架 | 生成service-biz-data代码 & 项目脚手架 |
| **应用代码** | | |
| `app/` | 应用服务 | 见 §1.2、§1.4 |
| `pkg/` | 跨服务复用的机制代码 | 只放机制，不放业务端口 |
| **前端与部署** | | |
| `clients/` | 前端与共享 TS 包 | 端目录与共享包分开放 |
| `deploy/` | Docker Compose 与单元服务定义 | Compose 与服务定义 |
| **文档** | | |
| `docs/` | 规格、约束、决策记录、OpenAPI、运维与事故记录 | `docs/spec/` 规格文档，`docs/agents/rules/` 约束正文 |
| **产物** | | |
| `_output/` | 构建产物 | 不提交；`make clean` 清理 |

- 后端为单 module 结构，只有**一个 `go.mod`**；
- 根目录新增、删除或改变职责，必须同步本文件与 `AGENTS.md` 路由；不建第二套构建入口、第二套契约根或第二套文档根。
- `pkg/` 只放与业务无关的机制（如 scope 编解码、校验中间件包装）；机制需要依赖 `app/**` 时，说明放错了。

### 1.2 应用子路径

```
app/
├── service/<svc>/     领域服务
└── interface/<svc>/   接入层 / BFF
└── job/<svc>/ 其他类型
```

- `app/` 下按照应用分类添加一层目录；不建 `app/<svc>` 平铺；
- `<svc>` 是目录名、二进制名、配置包前缀与 Makefile 目标后缀的共同来源；同一单元四者一致。
- 一个单元一个目录，不再嵌套子单元；每个单元目录只有一个一行 `include ../../../Makefile.svc` 的 `Makefile`。
- 应用类型决定入站传输、出站数据形态与错误归属，不靠配置开关在两个形态间切换；见 §2.2。

### 1.3 `api` 目录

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

- `api` 是唯一契约模块，目录只放 `v1` 的 proto 与生成的 Go；不建 `v2`。
- `.proto` / `service` 拆分、HTTP 映射、错误 reason、生成模板与校验规则见 [`api.md`](./api.md)，本文件不重复。
- 生成的 TS 落 `clients/packages/types/src/gen`，OpenAPI 落 `docs/openapi/openapi.yaml`；生成物不手改。

### 1.4 `app` 目录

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

- `cmd/` 是唯一组合根：`main.go` 只做启动装配（配置读取与校验、`wireApp`、`app.Run`），不放业务、查询或路由；`wire.go` 只做 `wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp)`；`wire_gen.go` 由 wire 生成。不建 `internal/wire/` 与 `providers.go`。
- `configs/config.yaml` 只放启动配置的结构与不敏感默认值；DSN、密钥、下游地址走环境变量与 `${KEY:default}` 占位符；业务配置键禁止进 yaml（见 [`configuration.md`](./configuration.md)）。
- `internal/conf` 只描述启动配置：`conf.proto` 定结构，`conf.pb.go` 是生成物，`validate.go` 调 protovalidate，`helpers.go` 只做时长等字段解析；不写业务规则。
- `internal/server` 只放入站传输：创建 Kratos `http.Server` 或 `grpc.Server`、挂中间件、注册生成 handler、提供健康检查。出站 client 不放这里。
- `internal/service` 只实现生成传输接口：协议转换、调用 `biz`、原样返回错误；参数校验由中间件完成，权限判断不在本层。
- `internal/biz` 只放用例与纯逻辑：业务流程裁决、状态转移、规则判定、端口接口（Repo/client）。不 import `internal/server`、`internal/service`、`internal/data`
- `internal/data` 只放数据访问与外部服务出站。见 §1.5 与 §2.2。
- `migrations/`、`sqlc.yaml` 只属于领域服务；接入层不建库、不跑迁移。
- 每层 `ProviderSet` 与构造器同包；新增构造器只改本层 `ProviderSet`，`wire.go` 不动。
- 不建 `internal/model`、`internal/domain`、`internal/repository`、`pkg/bootstrap`、`internal/wire`；不建 `utils`/`common` 包兜业务。领域结构放 `biz`，存储行结构放 `data`，传输结构由 proto 生成。
- 测试与代码同包，放在被测层目录内；测试分层与命令以 [`test.md`](./test.md) 为准，本文件不重复。
- 中间件只挂横切关注点（recovery、scope、authz、validation），具体顺序以对应原型为准；权限点按传输 operation 登记在接入层，漏声明默认拒绝。

### 1.5 接入层 `data` 的拆分

接入层的 `internal/data` 是**出站依赖层**，不是仓储层；

- **一个下游 RPC service 一个适配器文件**：如 `fulfillment.v1.StoreService` → `store.go`。文件内同时放适配器实现与 `toBiz<X>` 转换，不把文件拆开。
- **每个适配器独占一条 gRPC 连接，对于特殊要求的app，可以使用连接池**；连接由适配器持有，`Data` 只负责按依赖顺序组装与统一关闭。新增下游 = 新增文件 + `Data` 加一个字段 + `Close` 加一行。
- **`data.go` 只做装配**：package 注释、`Data`、`NewData`、`Close`、`ProviderSet`；不放具体查询或下游方法。
- **类型不导出、构造器返回 `biz` 接口**：`storeRepo` 小写；`NewStoreRepo(d *Data) biz.StoreRepo`；不用 `wire.Bind`。
- **同名升级规则**：两个下游暴露同名 RPC service 时，文件名升级为 `<downstream>_<service>.go`（如 `fulfillment_store.go`），类型加下游前缀；没有冲突时保持 `<service>.go`。
- 接入层 `data` 不引入数据库驱动或者orm框架；下游错误用 `errors.FromError` 。

## 2. 代码组织

### 2.1 依赖方向

依赖只允许自上而下，反向依赖即错：

| 层 | 可以 import | 禁止 import |
| --- | --- | --- |
| `cmd` | `conf`、各层 `ProviderSet`、Kratos | 业务规则、具体查询 |
| `server` | 本服务 `api` 生成代码、`service`、`conf`、`pkg` | `biz`、`data` |
| `service` | 本服务 `api` 生成代码、`biz`、`pkg` | `data`、`server` |
| `biz` | `pkg`、本服务 `api` 的 `ErrorReason` 常量、标准库 | `server`、`service`、`data`、pgx、`sqlcgen` |
| `data`（领域服务） | `biz`、`sqlcgen`、pgx、`conf`、`pkg` | `service`、`server` |
| `data`（接入层） | `biz`、下游 `api`、`conf`、`pkg` | `service`、`server`、`sqlcgen`、pgx |

- 不 import 兄弟单元 `app/*/*/internal/**`；服务边界由 `depguard` 与 `script/boundary-check.sh` 焊死。
- `pkg/**` 不 import `app/**`；`tools/**` 不被 `app/**` import。
- 跨服务只经 `api/<svc>/v1` 的 gRPC 契约；不读别人的库，不 import 别人的 `internal`。

### 2.2 接入层与领域服务的分工

| 维度 | `app/service/<svc>`（领域服务） | `app/interface/<svc>`（接入层/BFF） |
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

- 接入层可以调多个领域服务做聚合，但**不直接连数据库**、不跑迁移、不复制业务规则。
- 领域服务需要调用其他服务时，下游 client 仍放本服务 `internal/data`，与仓储同层；不新建 `client` 层，不在 `service` 里直连。
- 外部依赖的窄端口与实现在**使用它的服务**内；`pkg/` 只放客户端包装、验签、重试、熔断等机制，不放业务端口。
- 两类单元都必须保持 Kratos 的 `cmd` + `configs` + `internal/{conf,server,service,biz,data}` 形态；不允许「领域服务写 HTTP」或「接入层直连 PG」的混合形态。

### 2.3 错误落在哪一层

- `biz` 定义并返回对外错误；错误构造与 reason 登记按 [`api.md`](./api.md) 的错误契约。
- `data` 只把已知基础设施错误翻译成 `biz` 错误或原样上抛，不造业务 reason。
- `service` 只做协议转换，原样返回；不重新分类、不改写 message。
- 接入层中间件处理参数校验、鉴权、scope、限流等横切错误；BFF 对下游错误原样透传（reason/code/message 不改写），只有自产拒绝才用接入层 ErrorReason；下游传输失败保持 503/504 + 空 reason。
- 错误守卫放源文件顶部；公开契约用 Kratos `errors.Is/Code/Reason`；已知类型用 `stderrors.AsType[T]`；根因用标准库 `errors.Is/As` 与 `WithCause`/`%w`；同文件标准库别名 `stderrors`。
- 启动配置/装配错误可直接 `fmt.Errorf` 并终止，不参与跨层 `errors.Is`。

### 2.4 文件与命名

- `biz.go`、`service.go`、`server.go` 只放对应层的 `ProviderSet`；`data.go` 只做装配。包注释放在该包的主文件，不放在 `ProviderSet` 文件。
- 一个 RPC service 一个文件；一个用例一个文件；一个仓储/适配目标一个文件；不按 `interface.go`、`impl.go`、`types.go` 机械拆分。
- 转换函数是包级函数：`data` 侧 `toBiz<X>`（存储行/下游 proto → biz），`service` 侧 `toProto<X>`（biz → proto）。不在 DTO/DO 上挂转换方法。
- 适配器/仓储具体类型不导出，构造器返回 `biz` 接口；不用 `wire.Bind` 补类型。
- I/O 方法第一个参数是 `context.Context`；`context.Context` 不进结构体；不用 `init()` 执行业务，`init()` 只允许登记 flag 等进程级副作用。
- 运行期错误一律返回；只有启动期失败（配置读取/校验、wire 装配、`app.Run` 启动）可以 `panic`/终止进程。不建 `utils`/`common` 包兜业务；共享机制放 `pkg/`，业务逻辑放 `biz`。

## 3. 代码约定的第一权威

### 3.1 权威顺序

1. **Kratos 官方文档与官方 `kratos-layout`** 是框架用法的第一权威：应用生命周期、`config` 读取、`wire` 组合根、`http.Server`/`grpc.Server`、中间件、错误模型、健康检查，按官方推荐写法。参考：<https://go-kratos.dev/> 与 <https://github.com/go-kratos/kratos-layout>。
2. **`staff` 与 `fulfillment` 是本仓的两个参考实现**：`staff` 是接入层原型，`fulfillment` 是领域服务原型。两者都严格按 Kratos layout 实施；新单元按类型复制对应原型，不以个人习惯或第三方仓库的布局为准。
3. **本文件与相关规则文档**是项目约束的确定来源：官方未规定、或本仓刻意偏离的地方，以本文件为准；本文件与官方冲突时，先停下确认并写回本文件，再落代码。
4. **冲突不得自行裁决**（`AGENTS.md` 全局规则 1）：官方与本文件不一致时，不允许在单个单元里私自选择；原型本身偏离官方时，先修原型，再复制。
5. 两个原型的结构差异只有应用类型带来的部分；新单元按类型复制结构，不复制业务
6. 不引入第三套命名：不出现 `server/<svc>`、`proto/`、`internal/wire`、`providers.go`、`domain/`、`model/`、`repository/`、`pkg/bootstrap`。这些名字在 Kratos 官方布局里没有位置。

### 3.2 新单元的判据

- 先选类型：业务规则与数据权威 → `app/service/<svc>`；端视图、聚合、鉴权前置 → `app/interface/<svc>`。
- 非示例类型: 可以查阅 kratos 官方文档，并进行一次调研该类型应用的最佳实现，不可自己决定
- 新增共享机制放 `pkg/`，并确认 `pkg` 不 import `app`；新增外部依赖端口放使用它的服务 `data`，`pkg` 只放机制；新增生成器放 `tools/`，只被 `go run`。

## 4. 技术栈

### 4.1 选型

| 关注点 | 选型 | 职责 |
| --- | --- | --- |
| 语言与模块 | Go；全仓单 `go.mod` | 后端全部单元 |
| 应用框架 | Kratos（v3 线） | 生命周期、配置、传输、中间件、错误模型 |
| 依赖注入 | `google/wire` | 组合根与 `ProviderSet` |
| 契约 | Protocol Buffers；buf 做 lint/breaking | proto-first，服务间 gRPC |
| 契约生成 | `protoc-gen-go` / `-go-grpc` / `-go-http`、`protoc-gen-es`、`protoc-gen-openapi` | Go/gRPC/HTTP/TS/OpenAPI |
| 校验 | protovalidate + `buf.validate` CEL | 请求与启动配置的运行时校验，不生成 `Validate()` |
| 数据访问 | PostgreSQL + pgx + sqlc 或者其他的方式 | 读/CRUD 生成，写路径手写并检查影响行数 |
| schema 与迁移 | goose | schema 唯一源；迁移是独立发布步骤 |
| 缓存 | Redis 单层 | 只放可丢数据；不存会造成资损的数据 |
| 事件 | RocketMQ + PG outbox | 领域事件，至少一次；不引调度服务 |
| 前端 | TypeScript / Taro / pnpm workspace；Android 用 Kotlin + Gradle | 端侧与共享类型 |
| 构建 | 后端 `make`；TS 侧 pnpm workspace；Android 侧 Gradle | 三套构建并存；CI 按改动路径过滤 |
| 运行 | Docker Compose + nginx；PG/Redis/MQ 云托管 | 同城 2 AZ、应用双活、库单主 |
| 观测 | Prometheus + Grafana + Loki + Alertmanager | 自建一套，独立 compose project |
| CI | GitHub Actions（待定） | 命令与版本不在 YAML 复制 |

### 4.2 明确不引入

| 不引入 | 理由 |
| --- | --- |
| API 网关产品 | nginx + Go 接入层已覆盖路由、鉴权前置与灰度 |
| PG 行级安全（RLS） | 连接池与批量任务的会话变量难控；用 Repo 签名 + 测试 |
| 独立调度服务 | 定时任务用 PG 租约在本服务内执行 |
| casbin 等策略引擎 | 固定角色 + 操作级权限点已够；策略文件会成为第二事实源 |
| 第三方分析 SDK / Sentry | 埋点与客户端错误复用自建通道 |
| 生成的 DAO / handler / 校验代码 | 写路径与视图裁剪必须可读可评审；校验规则在 proto 运行时执行 |
| 每服务独立 `go.mod` / `go.work` | 版本漂移与跨单元重构成本在单人维护下不可接受 |
| 多级缓存（进程内业务缓存） | 业务数据不进进程内缓存；只保留 Redis 一层 |
