# API 约束

接口定义、生成、错误、鉴权、幂等、分页、限流、服务间、版本与开放接口。

> 本文件是 API 约束的唯一正文；端点、字段、错误码清单在 `api/<svc>/v1/*.proto` 与生成物。

## 1. 定义与生成

- **API-def-01**：先写 proto（`api/<svc>/v1/`）契约，再生成服务端与客户端；禁止手写路由或 HTTP 结构体。
- **API-def-02**：一个 `.proto` 只声明一个 `service`，全部方法同文件；按资源拆多个 `service`；纯枚举文件（如 `error_reason.proto`）不声明 `service`。
- **API-def-03**：HTTP 映射显式声明；路径 `/v1/<resource>`；动作型 RPC 用 `:verb` 后缀。
- **API-def-04**：请求/响应不复用领域内部结构；字段与 `GLOSSARY.md` 对齐，禁止同义异名。
- **API-gen-01**：生成物入库、禁止手改；CI 跑 `make gen && git diff --exit-code`。
- **API-gen-02**：`buf.yaml` 负责 lint/breaking；`buf.gen.yaml` 根据 `api` 模块，生成 Go/gRPC/HTTP/TS；
  - OpenAPI/TS 只生成接入层 proto；接入层 package 名单由 `buf.gen.yaml` 的 `types` 配置决定（当前示例：`staff.v1.**`、`storefront.v1.**`）。
  - 校验规则写 `buf.validate` CEL，运行时 protovalidate 执行，不生成 `Validate()`。
- **API-gen-03**：客户端类型只从 `clients/packages/types` 取，禁止各端手抄。

## 2. 错误

- **API-err-01**：对外错误只用 Kratos `errors` helper；客户端会分支的业务 reason 登记 `error_reason.proto` 的 `ErrorReason` enum，调用点用 `.String()`；传输/内部 reason 用文件内稳定字面量；禁止裸 `errors.New` / `fmt.Errorf` 作为对外错误；不用 `protoc-gen-go-errors`。
- **API-err-02**：`reason` 是客户端分支依据，`code` 是 HTTP 状态，`message` 是随服务发布的中文文案；禁止数字业务码和 `message_key`；客户端按 `reason` 分支、按 `code` 判断可重试性、展示 `message`；文案表只承载非错误文案；传输失败 `reason` 可为空。
- **API-err-03**：enum 值只增不改名、不复用编号；废弃值保留并标 `deprecated`。
- **API-err-04**：业务拒绝用 `ErrorReason` + 对应 helper；范围/归属失败用 `*_NOT_FOUND`（404，不泄露存在性）；缺权限 403；未认证 401；参数校验 400 `VALIDATOR`；限流 429；内部/未预期 500；依赖不可用/超时 503/504。

## 3. 鉴权与请求头

- **API-auth-01**：用户令牌走 `Authorization: Bearer <opaque>`；后台由接入层注入签名 `X-Scope`（含过期）与 `X-Request-Id`；不同接入层部署单元按调用方隔离，禁止互相代发。
- **API-auth-02**：每个对外方法在 proto 注释声明权限点，接入层按 operation 登记同一映射，不一致 CI 阻断；校验只在接入层中间件；漏声明默认拒绝；公开端点显式声明 `perm: public` 或 `auth: signature` / `auth: appkey-hmac`；scope 禁止出现在请求体/query，服务端把它作为 Repo 第一参数。
- **API-auth-03**：`X-Request-Id` 贯穿接入层 → 服务 → 日志 → outbox → 审计；缺失由入口生成，禁止丢弃。
- **API-auth-04**：客户端最低版本在接入层校验（`min_version.<client>`）；来源：小程序包版本 + 基础库、Android `versionCode`、H5 构建号；低于下限返回固定 reason + 升级引导；配置变更留审计。

## 4. 幂等与重试

- **API-idem-01**：幂等按调用方分四类：用户写接口用 `idempotency_key`，PG 24h，唯一键 `(caller_type='user', caller_id=user_id, key)`；后台写接口同组件，按后台操作者维度唯一；渠道回调用渠道 `transaction_id` 唯一索引；开放接口用 `request_id`。scope 不参与幂等键。
- **API-idem-02**：只对同一 `idempotency_key` + 可重试状态重试，最多 2 次；可重试 = 429/5xx（带 `Retry-After`）；带 reason 的 4xx 不可重试；超时结果未知时禁止换新 key。
- **API-idem-03**：入站截止时间由接入层强制：长耗时写接口 10s，其余 3s；超时返回 504/503 + `Retry-After`。
- **API-idem-04**：幂等快照只对成功响应落盘（状态 + 响应体 + code）；业务拒绝不落快照并释放占位；同键并发等待首个结果。key 由客户端生成，≤64 字符 `[A-Za-z0-9_-]`，服务端只校验格式。
- **API-idem-05**：后台的所有写动作与运维动作必须带 `idempotency_key`，按 `(操作者 ID, key)` 去重；运维动作复用注册表幂等键，禁止以「点击一次」为幂等依据。

## 5. 分页、过滤与导出

- **API-page-01**：列表用 keyset 分页（`page_token` + `page_size`）；`page_size` 默认 20、上限 100；禁止深 `OFFSET`。
- **API-page-02**：过滤与排序字段走白名单；禁止接受任意字段名。
- **API-page-03**：导出阈值取 `export.sync_max_rows`（默认 5 万），禁止写死；超限走异步任务（返回 `job_id`，完成发站内消息，15 分钟签名链接直连对象存储，服务端不代理流量）；导出受 scope 约束并写审计；明文导出另需审批 + 水印。
- **API-page-04**：批量写返回 200 + `results[]`，每项含 `index` / `ok` / `reason` / `data`；部分成功不回滚；单次 ≤200；按 `(batch_id, index)` 幂等。
- **API-page-05**：文件上传走预签名 → 客户端直传 → `commit` 登记；服务端不代理文件流；`commit` 按 `upload_id` 幂等；未 commit 的临时对象 24h 清理。

## 6. 限流

- **API-lim-01**：限流两层——nginx 按 IP 粗限流 → 接入层令牌桶（按「调用方/终端 × 接口」）；维度优先级 调用方 > 终端 > 来源 IP > 数据范围，未认证用「终端 + IP」；只削峰不排队；超限返回 429 + `Retry-After` + reason（`RATE_LIMITED` / `QUOTA_EXHAUSTED`）；禁止 5xx 或自定义数字码；具体数值走 `rate.*` 配置，改动留审计。

## 7. 服务间与回调

- **API-in-01**：服务间只走 gRPC；服务层禁止暴露 HTTP；`google.api.http` 只在接入层 proto，公开 OpenAPI 只由接入层生成；metadata 带 `caller_service`；无用户上下文调用只能访问内部/聚合接口，禁止直查单据表。
- **API-cb-01**：第三方回调走 `/callback/<channel>` 或接入层专用未鉴权路由；禁止校验用户令牌；验签 + 渠道 `transaction_id` 唯一索引防重；不进 `idempotency_key` 组件；独立限流档。

## 8. 版本与兼容

- **API-ver-01**：只有 `v1`；只增不破：加字段、加 RPC 允许；删字段、改类型、改语义禁止；客户端必须容忍未知字段；`int64` 在 JSON 中为字符串。
- **API-ver-02**：废弃走 proto `deprecated` + 保留 ≥1 个发布周期 + 以客户端版本下线数据为依据，再删。
- **API-ver-03**：后端先行、前端滞后；禁止同窗口发布破坏性变更。

## 9. 开放接口

- **API-open-01**：对外接口独立 `/open/v1` 前缀；认证 = AppKey + HMAC 签名 + IP 白名单；限流按 AppKey；与用户令牌完全隔离；写接口只允许上报类。
- **API-open-02**：每个外部请求带 `request_id`；服务端 24h 去重并回放上次结果；`/open/v1` 只增不破；签名算法变更走新版本前缀；错误码与内部同一套生成。
- **API-open-03**：AppKey 绑定范围；只能读自己范围内数据；写接口强制打范围；越界 403 并审计。
