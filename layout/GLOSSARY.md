# GLOSSARY

本项目使用的结构与文档术语。

## 应用层（layer）

Kratos 的应用类型分类：`interface`、`service`、`admin`、`job`、`task`。`app/<layer>/<svc>` 的第一级目录；本项目当前使用 `interface`、`service`、`admin`。`admin` 经 `kratos-kit app new <name> --admin` 生成，目录为 `app/admin/<svc>`，元数据 `layer = "admin"`；除目录与层名外与 `service` 完全一致（同 gRPC 骨架、同端口、同组件与生成流程）。按职责区分：`admin` 面向运营侧，通常数据权限更高、隔离要求更高。

## 领域服务

`service` / `admin` 层应用：只开 gRPC 对内服务，持有业务规则与数据权威，经 `internal/data` 访问 PostgreSQL 或外部依赖。**避免**：接入层、BFF。

## 接入层（BFF）

`interface` 层应用：只暴露 HTTP，负责端视图、聚合、鉴权前置、scope 注入与下游协议转换；出站经 `internal/data` 调用领域服务 gRPC，不直连数据库。**避免**：领域服务、网关。

## 下游

接入层出站调用的目标服务边界，按 RPC service 计数。

## 应用单元

`app/<layer>/<svc>` 下的一个目录；目录名同时是二进制名、配置包前缀与 Makefile 目标后缀。

## 组件

由 kratos-kit 安装到应用的结构化集成单元（如 `postgres`、`sqlc`、`redis`、`grpc-client`、`logging`、`tracing`、`auth`），包含依赖、配置、代码与装配缝片段；只经 `kratos-kit app component add` 安装。**避免**：中间件（中间件由组件安装，本身不是组件）、插件。

## 装配缝

应用骨架文件中留给组件与生成器追加内容的固定插入点（以 `// kratos-kit:` 注释标记，如 `ProviderSet`、`conf.proto`、`data.go`、中间件链）；只允许在标记处追加，标记之外不手改。**避免**：扩展点、hook。

## 项目元数据

项目根 `kratos-kit.toml` 的结构化登记表，记录项目、应用与已安装组件；由 kratos-kit 唯一写入，人和 agent 只读。**避免**：项目配置、manifest。

## 生成物

由 `make gen` 或 kratos-kit 命令生成并入库的代码与契约文件，如 `*.pb.go`、`conf.pb.go`、`wire_gen.go`、sqlc/TS/OpenAPI 输出；禁止手改。**避免**：手写代码、构建产物。

## 错误守卫

源文件顶部定义、可直接返回的对外错误值，如 `var ErrX = errors.NotFound(reason, message)`；同文件多个守卫用 `var ( ... )` 声明，调用点返回守卫而非即席构造。分层归属与 reason 规则见 `docs/agents/rules/coding.md` §1.3、§2.2。**避免**：错误码、reason 常量。

## 业务 reason

客户端用于分支判断的错误原因值；只有客户端会分支的业务原因才登记进 `error_reason.proto` 的 `ErrorReason` enum，其余在错误守卫内用稳定字面量。**避免**：错误码、message key。

## scope

接入层按调用方身份签发并注入（`X-Scope`）的请求上下文，包含身份、允许的数据范围与过期时间；服务端将其作为 Repo 第一参数限制数据访问，禁止出现在请求体/query，也不参与幂等键。**避免**：权限点、请求参数。

## idempotency_key

调用方为一次写操作生成的幂等键（≤64 字符 `[A-Za-z0-9_-]`）；服务端按调用者维度记录并在重试时回放成功响应，超时结果未知时禁止换新 key。用于用户与后台写接口，不用于渠道回调。**避免**：request_id、transaction_id。

## transaction_id

外部渠道分配的交易流水号；渠道回调按它建唯一索引防重，不走 `idempotency_key` 组件。**避免**：幂等键、内部订单号。

## request_id

开放接口（`/open/v1`）每个外部请求携带的幂等键；服务端 24h 去重并回放上次结果。与链路追踪用的 `X-Request-Id` 不是同一概念。**避免**：X-Request-Id、idempotency_key。

## X-Request-Id

贯穿接入层 → 服务 → 日志 → outbox → 审计的请求追踪 ID；缺失由入口生成，禁止丢弃。**避免**：request_id、幂等键。

## 设计文档

`docs/spec/` 中的当前事实与设计，描述系统或流程“是什么、为什么、在哪里”，用陈述句并链接唯一事实源；
不承载规范性“必须/禁止”，规范性内容链接到约束。**避免**：架构规范、技术方案。

## 约束

`docs/agents/rules/` 中的可判定规范条目，描述“必须/禁止/数值策略”及作用范围，带稳定编号；是规范性要求的唯一正文。
**避免**：设计文档、规范文档。

## 决策记录

`docs/adr/` 中按时间记录、难以回退的架构或工程决策及取舍；记录当时理由，不随实现变化改写。
**避免**：变更日志、设计文档。
