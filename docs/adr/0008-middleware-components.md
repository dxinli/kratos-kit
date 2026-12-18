# 中间件以组件形态安装

`recovery` / `validation` 是应用骨架的核心中间件，固定存在。认证、请求日志、链路追踪等中间件需要可插拔，但不应成为第二套“组件”概念：用户安装的是 `auth` / `logging` / `tracing` 组件，组件通过服务端装配缝把中间件插入固定槽位。

## 决策

1. **中间件不是组件**：`GLOSSARY` 的“中间件”条目保持原义；组件是用户可见的安装单元，中间件是组件安装的实现细节。
2. **三个内置中间件组件**：`logging`（Kratos core logging，复用 main 的 `*slog.Logger`）、`tracing`（Kratos contrib otel + OTel SDK OTLP）、`auth`（Kratos contrib JWT，HS256）。三者都允许 service / admin / interface。
3. **固定语义槽位**：两层 server 模板在 `recovery.Recovery()` 与 `validationMiddleware()` 之间预留三个标记：
   `// kratos-kit:middleware-tracing` → `// kratos-kit:middleware-logging` → `// kratos-kit:middleware-auth`。
   组件只在自己的槽位追加一行中间件调用，链顺序固定为 recovery → tracing → logging → auth → validation，不随安装先后变化。
4. **构造器参数缝**：server 构造器改为多行签名，参数列表末尾带 `// kratos-kit:server-params`；组件把配置/provider 参数追加在标记之后。`gen api` 把 service 参数插在标记之前，保持组件参数的位置。
5. **Provider 缝**：`server/server.go` 的 `ProviderSet` 带 `// kratos-kit:server-providers`。需要生命周期的组件（tracing）把 `observability.NewTracerProvider` 加进去，provider 的 cleanup 由 wire 在进程退出时调用。
6. **层感知 seam**：`component.toml` 的 seam 可声明 `layers`；安装与 `app list --check` 只处理当前 app 层适用的 seam。service / admin 的 `grpc.go` 与 interface 的 `http.go` 是两个目标，组件为每个目标各声明一条 seam。
7. **配置形状**：组件配置放 `Bootstrap` 根（`auth = 4`、`tracing = 5`），不扩展 `message Server`；`config-data-root` 创建 `auth:` / `tracing:` 根。`auth.secret` 与 `tracing.service_name` 必填，由 `Bootstrap.Validate()` 在启动期校验。
8. **认证语义**：JWT HS256，`Authorization: Bearer <token>`；`grpc.health.v1.Health/*` 与 `grpc.reflection.*` 始终放行（容器探针不带令牌），额外前缀用 `auth.skip_prefixes`；claims 通过 contrib `jwt.FromContext` 读取。
9. **追踪生命周期**：tracing 组件安装 `internal/observability/tracing.go`，构造 OTLP gRPC exporter、`sdktrace.TracerProvider`、资源 `service.name`、采样率，并 `otel.SetTracerProvider`；shutdown 由 wire cleanup 负责。`sample_ratio` / `insecure` 在 config.yaml 用字面量，默认 resolver 不对 `${...}` 做类型转换。

## Considered Options

- **把 contributing 中间件做成一个 `observability` 组件**：被否决。日志与追踪可独立安装；认证与可观测性生命周期不同；一个组件会让 `--dry-run`、版本与回滚粒度变粗。
- **给中间件 priority / order 字段做通用排序**：被否决。v1 只有三个固定语义槽位，固定标记实现简单、结果可预期；未来出现需要任意排序的组件时再扩展 seam。
- **把配置放进 `message Server`**：被否决。认证与追踪是应用级配置，不是某个传输的配置；放进 `Server` 还要扩 `proto_fields` 的消息白名单与字段号空间。
- **中间件只装壳，provider 由用户手写**：被否决。tracing 的难点正是在进程生命周期里创建/关闭 provider；只装壳会得到默认 no-op tracer。
- **保持单行构造器，用 wire provider 注入 middleware**：被否决。多个 `middleware.Middleware` 类型无法在 wire 中区分，且构造器仍要增加参数；显式 `server-params` 缝更直接。
- **在 `auth` 中放行所有 health 请求由用户配置**：被否决。遗漏会让 compose healthcheck 永远失败；health/reflection 放行是契约，额外前缀才可配置。

## Consequences

- 两层 `conf.proto` 都有 `bootstrap-fields`；服务层不再只有 `bootstrap-data`。
- `app new` 的 server 模板变成多行构造器并带三个中间件标记与 `server-providers` 标记；golden 与测试 fixture 同步更新。
- `gen api` 的构造器参数插入识别 `server-params`，旧单行骨架保持原行为。
- `app list --check` 渲染 seam 片段并与目标内容比较，删除中间件行会报 drift；不再只检查 marker 是否存在。
- 新增依赖：JWT contrib + `golang-jwt/jwt/v5`；OTel contrib + `otel` / `otel/trace` / `otel/sdk` / OTLP exporter。版本由组件清单写入，已有条目按版本策略保留。
- 运行期：auth 应用缺少 `AUTH_SECRET` 时启动失败；health/reflection 不带令牌可用；tracing 在 collector 不可用时启动不失败（exporter 惰性），span 在后台批处理失败。

**Status**: accepted (2026-12-15)。关联 ADR-0002、ADR-0003、ADR-0007。