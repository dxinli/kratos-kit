# 编码与契约约束

本文件是代码组织、API、配置、测试约束的唯一正文。设计背景与实现落点见
[`docs/spec/architecture.md`](../../spec/architecture.md)。

条目编号稳定，评审与 agent 输出可直接引用；每条约束只表达一个断言。理由与机制说明放在设计文档或 ADR；
“检查”只列真实存在的门禁。

## 1 架构与代码组织

### 1.1 结构与边界

- **ARCH-struct-01**：全仓只有一个 Go module（根 `go.mod`），不新建第二份 `go.mod` 或 `go.work`。
- **ARCH-struct-02**：根目录新增、删除或职责变更必须同步更新 [`docs/spec/architecture.md`](../../spec/architecture.md) 与 `AGENTS.md` 路由。
- **ARCH-struct-03**：不建第二套构建入口、第二套契约根或第二套文档根。
- **ARCH-struct-04**：`pkg/` 只放与业务无关的机制（如共享客户端包装、验签、重试、熔断），不放业务端口或业务逻辑。
- **ARCH-struct-05**：`app/` 按应用类型分一层子目录（`app/service/<svc>`、`app/interface/<svc>` 等），不建平铺的 `app/<svc>`。
- **ARCH-struct-06**：`<svc>` 目录名同时是二进制名、配置包前缀与 Makefile 目标后缀，同一单元四者必须一致。
- **ARCH-struct-07**：一个单元一个目录，不再嵌套子单元；每个单元目录只有一个一行 `include ../../../Makefile.svc` 的 `Makefile`。
- **ARCH-struct-08**：应用类型决定入站传输、出站数据形态与错误归属，不靠配置开关在两个形态间切换。
- **ARCH-struct-09**：`api/` 是唯一对外契约模块，目录只放 `v1` 的 proto 与生成的 Go，不建 `v2`。
- **ARCH-struct-10**：`app/interface` 不建 `migrations/`、`sqlc.yaml`，不直连数据库或跑迁移。
- **ARCH-struct-11**：跨服务只经 `api/<svc>/v1` 的 gRPC 契约；不读别的服务的库、不 import 兄弟单元的 `internal`。检查：`script/boundary-check.sh`。
- **ARCH-struct-12**：运行期不依赖外部调度服务；定时任务用 PG 租约在本服务内执行。

### 1.2 依赖方向

- **ARCH-dep-01**：`cmd` 只可 import `conf`、各层 `ProviderSet` 与 Kratos；不得承载业务规则或具体查询。
- **ARCH-dep-02**：`server` 只可 import 本服务 `api` 生成代码、`service`、`conf`、`pkg`；禁止 import `biz`、`data`。
- **ARCH-dep-03**：`service` 只可 import 本服务 `api` 生成代码、`biz`、`pkg`；禁止 import `data`、`server`。
- **ARCH-dep-04**：`biz` 只可 import `pkg`、本服务 `api` 的 `ErrorReason` 常量与标准库；禁止 import `server`、`service`、`data`、pgx、`sqlcgen`。
- **ARCH-dep-05**：`data`（领域服务）只可 import `biz`、`sqlcgen`、pgx、`conf`、`pkg`；禁止 import `service`、`server`。
- **ARCH-dep-06**：`data`（接入层）只可 import `biz`、下游 `api`、`conf`、`pkg`；禁止 import `service`、`server`、`sqlcgen`、pgx。
- **ARCH-dep-07**：不 import 兄弟单元 `app/*/*/internal/**`；服务边界由 `depguard` 与 `script/boundary-check.sh` 焊死。检查：`make lint`。
- **ARCH-dep-08**：`pkg/**` 不 import `app/**`。检查：`golangci-lint` depguard。
- **ARCH-dep-09**：领域服务需要调用其他服务时，下游 client 放本服务 `internal/data`，不新建 `client` 层，不在 `service` 里直连。
- **ARCH-dep-10**：外部依赖的窄端口与实现放使用它的服务内，不集中到 `pkg/`。

### 1.3 分层职责

- **ARCH-layer-01**：`cmd/` 是唯一组合根；`main.go` 只做启动装配（配置读取与校验、`wireApp`、`app.Run`），不放业务、查询或路由。
- **ARCH-layer-02**：`cmd/wire.go` 只做 `wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newApp)`；`wire_gen.go` 由 wire 生成，不手改；不建 `internal/wire/` 与 `providers.go`。
- **ARCH-layer-03**：`configs/config.yaml` 只放启动配置结构与不敏感默认值；DSN、密钥、下游地址走环境变量与 `${KEY:default}` 占位符；业务配置键不得进 yaml。
- **ARCH-layer-04**：`internal/conf` 只描述启动配置：`conf.proto` 定结构、`conf.pb.go` 是生成物、`validate.go` 调 protovalidate、`helpers.go` 只做时长等字段解析；不写业务规则。
- **ARCH-layer-05**：`internal/server` 只放入站传输：创建 Kratos `http.Server` 或 `grpc.Server`、挂中间件、注册生成 handler、提供健康检查；出站 client 不放这里。
- **ARCH-layer-06**：`internal/service` 只实现生成传输接口：协议转换、调用 `biz`、原样返回错误；参数校验由中间件完成；权限判断不在本层。
- **ARCH-layer-07**：`internal/biz` 只放用例与纯逻辑（业务流程裁决、状态转移、规则判定、端口接口）；不 import `server`、`service`、`data`。
- **ARCH-layer-08**：`internal/data` 只放数据访问与外部服务出站；具体形态按应用类型见本文件 §1.2 与 [`architecture.md`](../../spec/architecture.md) 的“请求链路与依赖”。
- **ARCH-layer-09**：`migrations/`、`sqlc.yaml` 只属于领域服务。
- **ARCH-layer-10**：每层 `ProviderSet` 与构造器同包；新增构造器只改本层 `ProviderSet`，`wire.go` 不动。
- **ARCH-layer-11**：不建 `internal/model`、`internal/domain`、`internal/repository`、`pkg/bootstrap`、`internal/wire`；领域结构放 `biz`，存储行结构放 `data`，传输结构由 proto 生成。
- **ARCH-layer-12**：中间件只挂横切关注点（recovery、scope、authz、validation），顺序以 `kratos-kit app new` 生成的骨架为准；权限点按传输 operation 登记在接入层，漏声明默认拒绝。
- **ARCH-layer-13**：接入层 `internal/data` 每个下游 RPC service 一个适配器文件（如 `orders.v1.StoreService` → `store.go`）；适配器实现与 `toBiz<X>` 转换同文件，不拆开。
- **ARCH-layer-14**：每个下游适配器独占一条 gRPC 连接（特殊要求的 app 可使用连接池）；连接由适配器持有，`Data` 只按依赖顺序组装并统一关闭；新增下游 = 新文件 + `Data` 加字段 + `Close` 加一行。
- **ARCH-layer-15**：接入层 `data.go` 只做装配：包注释、`Data`、`NewData`、`Close`、`ProviderSet`；不放具体查询或下游方法。
- **ARCH-layer-16**：两个下游暴露同名 RPC service 时，文件名升级为 `<downstream>_<service>.go`（如 `orders_store.go`），类型加下游前缀；无冲突保持 `<service>.go`。
- **ARCH-layer-17**：接入层 `data` 不引入数据库驱动或 ORM 框架；下游错误用 `errors.FromError`。
- **ARCH-layer-18**：接入层可以调多个领域服务聚合，但不复制业务规则。
- **ARCH-layer-19**：两类单元都必须保持 Kratos 的 `cmd` + `configs` + `internal/{conf,server,service,biz,data}` 形态；不允许领域服务写 HTTP 或接入层直连 PG 的混合形态。
- **ARCH-layer-20**：`biz` 定义并返回对外错误；构造与 reason 登记按本文件 §2.2。
- **ARCH-layer-21**：`data` 只把已知基础设施错误翻译成 `biz` 错误或原样上抛，不造业务 reason。
- **ARCH-layer-22**：`service` 只做协议转换、原样返回错误；不重新分类、不改写 message。
- **ARCH-layer-23**：接入层中间件处理参数校验、鉴权、scope、限流等横切错误；BFF 对下游错误原样透传（reason/code/message 不改写），只有自产拒绝才用接入层 `ErrorReason`；下游传输失败保持 503/504 + 空 reason。
- **ARCH-layer-24**：错误守卫放源文件顶部；公开契约用 Kratos `errors.Is/Code/Reason`；已知类型用 `stderrors.AsType[T]`；根因用标准库 `errors.Is/As` 与 `WithCause`/`%w`；同文件标准库别名 `stderrors`。
- **ARCH-layer-25**：启动配置/装配错误可直接 `fmt.Errorf` 并终止，不参与跨层 `errors.Is`。
- **ARCH-layer-26**：下游适配器与仓储具体类型不导出，构造器返回 `biz` 接口；不用 `wire.Bind`。

### 1.4 文件与命名

- **ARCH-name-01**：`biz.go`、`service.go`、`server.go` 只放对应层 `ProviderSet`；`data.go` 只做装配；包注释放该包主文件，不放 `ProviderSet` 文件。
- **ARCH-name-02**：一个 RPC service 一个文件；一个用例一个文件；一个仓储/适配目标一个文件；不按 `interface.go`、`impl.go`、`types.go` 机械拆分。
- **ARCH-name-03**：转换函数是包级函数：`data` 侧 `toBiz<X>`（存储行/下游 proto → biz），`service` 侧 `toProto<X>`（biz → proto）；不在 DTO/DO 上挂转换方法。
- **ARCH-name-04**：I/O 方法第一个参数是 `context.Context`；`context.Context` 不进结构体；不用 `init()` 执行业务，`init()` 只允许登记 flag 等进程级副作用。
- **ARCH-name-05**：运行期错误一律返回；只有启动期失败（配置读取/校验、wire 装配、`app.Run` 启动）可以 `panic`/终止进程。
- **ARCH-name-06**：不建 `utils`/`common` 包兜业务；共享机制放 `pkg/`，业务逻辑放 `biz`。

### 1.5 技术选型边界

- **ARCH-stack-01**：技术权威顺序以 `AGENTS.md` 全局规则 1 为准；应用骨架以 `kratos-kit app new` 生成为准；官方未规定或本仓刻意偏离处以本仓文档为准；冲突时先停下确认并写回文档，不在单个单元私自选择。
- **ARCH-stack-02**：新单元先判类型：业务规则与数据权威 → `app/service/<svc>`；端视图、聚合、鉴权前置 → `app/interface/<svc>`。
- **ARCH-stack-03**：非示例应用类型必须查 Kratos 官方文档并做一次最佳实践调研，不自行决定。
- **ARCH-stack-04**：不引入 API 网关产品、PG 行级安全（RLS）、独立调度服务、casbin 等策略引擎、第三方分析 SDK / Sentry、多级进程内业务缓存；理由见 [`architecture.md`](../../spec/architecture.md) §8。
- **ARCH-stack-05**：除已选定的 sqlc 生成物外，不引入生成的 DAO / handler / 校验代码；写路径与视图裁剪必须可读可评审，校验规则在 proto 运行时执行。
- **ARCH-stack-06**：数据访问使用 PostgreSQL + pgx + sqlc 或其他经确认的方式；读/CRUD 生成，写路径手写并检查影响行数。
- **ARCH-stack-07**：schema 唯一源是 goose 迁移；迁移是独立发布步骤。
- **ARCH-stack-08**：Redis 单层只放可丢数据，不存会造成资损的数据；业务数据不进进程内缓存。
- **ARCH-stack-09**：领域事件使用 RocketMQ + PG outbox，至少一次；不引调度服务。

### 1.6 kratos-kit 使用约束

- **ARCH-kit-01**：新增应用只经 `kratos-kit app new <name> --service|--interface` 生成；层按 ARCH-stack-02 选择；禁止手工新建或复制应用目录。
- **ARCH-kit-02**：安装组件前必须先用 `kratos-kit app component list` 核对组件名、允许层、requires 与 generator，并用 `kratos-kit app component list <app>` 确认已装状态；组件只经 `kratos-kit app component add <app> <component>...` 安装，不手工修改 conf/config/装配缝或绕过层限制。
- **ARCH-kit-03**：已有组件文件但未登记时先运行 `kratos-kit app list --check` 确认漂移，再按提示用 `kratos-kit app component add <app> <component> --adopt` 登记并补装配缝；不手工编辑 `kratos-kit.toml`（元数据写入约束见 TOOL-12）。
- **ARCH-kit-04**：代码骨架生成顺序：表模式先安装 `sqlc`（自动带 `postgres`）再 `kratos-kit gen data <app> --all|--table <t>...`；下游模式先安装 `grpc-client` 再 `gen data <app> --downstream <app>.<RpcService>`；标准 CRUD proto 先用 `kratos-kit gen proto <app>`，再用 `kratos-kit gen api <app>`；`gen proto` 不运行 buf/wire；interface 的 proto 手写，不经 `gen proto`。
- **ARCH-kit-05**：结构性变更完成后用 `kratos-kit app list --check` 校验登记表与文件系统一致；生成/安装命令的 `--dry-run` 与 `--check` 互斥，`--adopt` 只登记已有文件、不重写叶子文件。

## 2 API 约束

接口定义、生成、错误、鉴权、幂等、分页、限流、服务间、版本与开放接口。端点、字段、错误码清单在
`api/<svc>/v1/*.proto` 与生成物；契约与生成机制见 [`architecture.md`](../../spec/architecture.md) §5。

### 2.1 定义与生成

- **API-def-01**：先写 proto（`api/<svc>/v1/`）契约，再生成服务端与客户端；禁止手写路由或 HTTP 结构体。
- **API-def-02**：一个 `.proto` 只声明一个 `service`，全部方法同文件；按资源拆多个 `service`；纯枚举文件（如 `error_reason.proto`）不声明 `service`。
- **API-def-03**：HTTP 映射显式声明；路径 `/v1/<resource>`；动作型 RPC 用 `:verb` 后缀。
- **API-def-04**：请求/响应不复用领域内部结构；字段与 `GLOSSARY.md` 对齐，禁止同义异名。
- **API-gen-01**：生成物入库、禁止手改；CI 跑 `make gen && git diff --exit-code`。
- **API-gen-02**：`buf.yaml` 负责 lint/breaking；`buf.gen.yaml` 根据 `api` 模块生成 Go/gRPC/HTTP/TS；OpenAPI/TS 只生成接入层 proto，`make gen` 按 `app/interface/*` 生成 `--path`，由 `buf.gen.client.yaml` 限定范围；校验规则写 `buf.validate` CEL，运行时 protovalidate 执行，不生成 `Validate()`。
- **API-gen-03**：客户端类型只从 `clients/packages/types` 取，禁止各端手抄。

### 2.2 错误

- **API-err-01**：对外错误只用 Kratos `errors` helper；客户端会分支的业务 reason 登记 `error_reason.proto` 的 `ErrorReason` enum，调用点用 `.String()`；传输/内部 reason 用文件内稳定字面量；禁止裸 `errors.New` / `fmt.Errorf` 作为对外错误；不用 `protoc-gen-go-errors`。
- **API-err-02**：`reason` 是客户端分支依据，`code` 是 HTTP 状态，`message` 是随服务发布的中文文案；禁止数字业务码和 `message_key`；客户端按 `reason` 分支、按 `code` 判断可重试性、展示 `message`；文案表只承载非错误文案；传输失败 `reason` 可为空。
- **API-err-03**：enum 值只增不改名、不复用编号；废弃值保留并标 `deprecated`。
- **API-err-04**：业务拒绝用 `ErrorReason` + 对应 helper；范围/归属失败用 `*_NOT_FOUND`（404，不泄露存在性）；缺权限 403；未认证 401；参数校验 400 `VALIDATOR`；限流 429；内部/未预期 500；依赖不可用/超时 503/504。

### 2.3 鉴权与请求头

- **API-auth-01**：用户令牌走 `Authorization: Bearer <opaque>`；后台由接入层注入签名 `X-Scope`（含过期）与 `X-Request-Id`；不同接入层部署单元按调用方隔离，禁止互相代发。
- **API-auth-02**：每个对外方法在 proto 注释声明权限点，接入层按 operation 登记同一映射，不一致 CI 阻断；校验只在接入层中间件；漏声明默认拒绝；公开端点显式声明 `perm: public` 或 `auth: signature` / `auth: appkey-hmac`；scope 禁止出现在请求体/query，服务端把它作为 Repo 第一参数。
- **API-auth-03**：`X-Request-Id` 贯穿接入层 → 服务 → 日志 → outbox → 审计；缺失由入口生成，禁止丢弃。
- **API-auth-04**：客户端最低版本在接入层校验（`min_version.<client>`）；来源：小程序包版本 + 基础库、Android `versionCode`、H5 构建号；低于下限返回固定 reason + 升级引导；配置变更留审计。

### 2.4 幂等与重试

- **API-idem-01**：幂等按调用方分四类：用户写接口用 `idempotency_key`，PG 24h，唯一键 `(caller_type='user', caller_id=user_id, key)`；后台写接口同组件，按后台操作者维度唯一；渠道回调用渠道 `transaction_id` 唯一索引；开放接口用 `request_id`；scope 不参与幂等键。
- **API-idem-02**：只对同一 `idempotency_key` + 可重试状态重试，最多 2 次；可重试 = 429/5xx（带 `Retry-After`）；带 reason 的 4xx 不可重试；超时结果未知时禁止换新 key。
- **API-idem-03**：入站截止时间由接入层强制：长耗时写接口 10s，其余 3s；超时返回 504/503 + `Retry-After`。
- **API-idem-04**：幂等快照只对成功响应落盘（状态 + 响应体 + code）；业务拒绝不落快照并释放占位；同键并发等待首个结果；key 由客户端生成，≤64 字符 `[A-Za-z0-9_-]`，服务端只校验格式。
- **API-idem-05**：后台的所有写动作与运维动作必须带 `idempotency_key`，按 `(操作者 ID, key)` 去重；运维动作复用注册表幂等键，禁止以「点击一次」为幂等依据。

### 2.5 分页、过滤与导出

- **API-page-01**：列表用 keyset 分页（`page_token` + `page_size`）；`page_size` 默认 20、上限 100；禁止深 `OFFSET`。
- **API-page-02**：过滤与排序字段走白名单；禁止接受任意字段名。
- **API-page-03**：导出阈值取 `export.sync_max_rows`（默认 5 万），禁止写死；超限走异步任务（返回 `job_id`，完成发站内消息，15 分钟签名链接直连对象存储，服务端不代理流量）；导出受 scope 约束并写审计；明文导出另需审批 + 水印。
- **API-page-04**：批量写返回 200 + `results[]`，每项含 `index` / `ok` / `reason` / `data`；部分成功不回滚；单次 ≤200；按 `(batch_id, index)` 幂等。
- **API-page-05**：文件上传走预签名 → 客户端直传 → `commit` 登记；服务端不代理文件流；`commit` 按 `upload_id` 幂等；未 commit 的临时对象 24h 清理。

### 2.6 限流

- **API-lim-01**：限流两层——nginx 按 IP 粗限流 → 接入层令牌桶（按「调用方/终端 × 接口」）；维度优先级 调用方 > 终端 > 来源 IP > 数据范围，未认证用「终端 + IP」；只削峰不排队；超限返回 429 + `Retry-After` + reason（`RATE_LIMITED` / `QUOTA_EXHAUSTED`）；禁止 5xx 或自定义数字码；具体数值走 `rate.*` 配置，改动留审计。

### 2.7 服务间与回调

- **API-in-01**：服务间只走 gRPC；服务层禁止暴露 HTTP；`google.api.http` 只在接入层 proto，公开 OpenAPI 只由接入层生成；metadata 带 `caller_service`；无用户上下文调用只能访问内部/聚合接口，禁止直查单据表。
- **API-cb-01**：第三方回调走 `/callback/<channel>` 或接入层专用未鉴权路由；禁止校验用户令牌；验签 + 渠道 `transaction_id` 唯一索引防重；不进 `idempotency_key` 组件；独立限流档。

### 2.8 版本与兼容

- **API-ver-01**：只有 `v1`；只增不破：加字段、加 RPC 允许；删字段、改类型、改语义禁止；客户端必须容忍未知字段；`int64` 在 JSON 中为字符串。
- **API-ver-02**：废弃走 proto `deprecated` + 保留 ≥1 个发布周期 + 以客户端版本下线数据为依据，再删。
- **API-ver-03**：后端先行、前端滞后；禁止同窗口发布破坏性变更。

### 2.9 开放接口

- **API-open-01**：对外接口独立 `/open/v1` 前缀；认证 = AppKey + HMAC 签名 + IP 白名单；限流按 AppKey；与用户令牌完全隔离；写接口只允许上报类。
- **API-open-02**：每个外部请求带 `request_id`；服务端 24h 去重并回放上次结果；`/open/v1` 只增不破；签名算法变更走新版本前缀；错误码与内部同一套生成。
- **API-open-03**：AppKey 绑定范围；只能读自己范围内数据；写接口强制打范围；越界 403 并审计。

## 3 配置约束

- **CFG-01**：启动配置只由 Kratos `config` 从 `configs/config.yaml` + 环境变量读一次。
- **CFG-02**：配置结构由 `internal/conf/conf.proto` 经 `buf.gen.config.yaml` 生成 `conf.pb.go`；手写 `validate.go`（`Validate()` 调 protovalidate）与 `helpers.go`（时长等字段解析）。
- **CFG-03**：proto 只描述结构，默认值留在 YAML；密钥、DSN、下游地址走环境变量（前缀为 app 名大写下划线，如 `ORDERS_`），用 `${KEY:default}` 占位符落入嵌套字段。
- **CFG-04**：启动配置校验只由 `Bootstrap.Validate()` 的 protovalidate 规则完成，在 wire 之前失败；生成代码直接使用校验后的值，不手写 nil / 空值哨兵校验（可选语义用 proto3 `optional`）。
- **CFG-05**：环境变量键按 app 前缀命名（如 `<APP>_DATABASE_DSN`、`<APP>_AUTH_SECRET`）。
- **CFG-06**：业务配置由项目自行定义来源、版本、下发与回滚策略，并保持单一事实源。

## 4 测试约束

- **TEST-01**：单元测试面向 `biz` 纯逻辑（状态迁移、规则求值、分配、守卫、权限判定），表驱动；命令 `make test`；进 PR 门禁。
- **TEST-02**：集成测试覆盖 `data` 与跨服务事务，连真 PG；每包独立测试库，先跑 goose 迁移；命令 `make test-integration`；进 PR 门禁。
- **TEST-03**：端到端按项目需要补充 staging 冒烟；不进 PR 门禁。
- **TEST-04**：测试与代码同包，放在被测层目录内。
