# 能力规则包：api-policies

本文件约束对外 API 的鉴权、请求头、幂等与重试、分页/过滤/导出/上传、限流、开放接口与回调策略；条目编号稳定。

## 1 鉴权与请求头

- **POLICY-auth-01**：用户令牌走 `Authorization: Bearer <opaque>`；后台由接入层注入签名 `X-Scope`（含过期）与 `X-Request-Id`；不同接入层部署单元按调用方隔离，禁止互相代发。
- **POLICY-auth-02**：每个对外方法在 proto 注释声明权限点，接入层按 operation 登记同一映射，不一致 CI 阻断；校验只在接入层中间件；漏声明默认拒绝；公开端点显式声明 `perm: public` 或 `auth: signature` / `auth: appkey-hmac`；scope 禁止出现在请求体或 query，服务端把它作为 Repo 第一参数；接入层中间件处理参数校验、鉴权、scope、限流等横切错误。
- **POLICY-auth-03**：`X-Request-Id` 贯穿接入层 → 服务 → 日志 → 审计；缺失由入口生成，禁止丢弃。
- **POLICY-auth-04**：客户端最低版本在接入层校验（`min_version.<client>`）；来源：小程序包版本与基础库、Android `versionCode`、H5 构建号；低于下限返回固定 reason 与升级引导；配置变更留审计。

## 2 幂等与重试

- **POLICY-idem-01**：幂等按调用方分四类：用户写接口用 `idempotency_key`（持久化 {{policy:"api.idempotency.ttl"}}，唯一键 `(caller_type='user', caller_id=user_id, key)`）；后台写接口见 POLICY-idem-05；外部回调按 `transaction_id` 建唯一索引去重；开放接口用 `request_id`；`scope` 不参与幂等键。
- **POLICY-idem-02**：只对同一 `idempotency_key` 与可重试状态重试，最多 2 次；可重试 = 429/5xx（带 `Retry-After`）；带 reason 的 4xx 不可重试；超时结果未知时禁止换新 key。
- **POLICY-idem-03**：入站截止时间由接入层强制：长耗时写接口 10s，其余 3s；超时返回 504/503 + `Retry-After`。
- **POLICY-idem-04**：幂等快照只对成功响应落盘（状态 + 响应体 + code）；业务拒绝不落快照并释放占位；同键并发等待首个结果；key 由客户端生成，不超过 64 字符且仅含 `[A-Za-z0-9_-]`，服务端只校验格式。
- **POLICY-idem-05**：后台的所有写动作与运维动作必须带 `idempotency_key`，按 `(操作者 ID, key)` 去重；运维动作复用注册表幂等键，禁止以“点击一次”为幂等依据。

## 3 分页、过滤、导出与上传

- **POLICY-page-01**：列表用 keyset 分页（`page_token` + `page_size`）；`page_size` 默认 {{policy:"api.page.default_size"}}、上限 {{policy:"api.page.max_size"}}；禁止深 `OFFSET`。
- **POLICY-page-02**：过滤与排序字段走白名单；禁止接受任意字段名。
- **POLICY-page-03**：导出阈值取 `api.export.sync_max_rows`（默认 {{policy:"api.export.sync_max_rows"}}），禁止写死；超限走异步任务（返回 `job_id`，完成发站内消息，15 分钟签名链接直连对象存储，服务端不代理流量）；导出受 scope 约束并写审计；明文导出另需审批与水印。
- **POLICY-page-04**：批量写返回 200 + `results[]`，每项含 `index` / `ok` / `reason` / `data`；部分成功不回滚；单次不超过 {{policy:"api.batch.max_items"}}；按 `(batch_id, index)` 幂等。
- **POLICY-page-05**：文件上传走预签名 → 客户端直传 → `commit` 登记；服务端不代理文件流；`commit` 按 `upload_id` 幂等；未 commit 的临时对象在 {{policy:"api.upload.temp_ttl"}} 后清理。

## 4 限流、开放接口与回调

- **POLICY-lim-01**：限流两层——nginx 按 IP 粗限流 → 接入层令牌桶（按“调用方/终端 × 接口”）；维度优先级 调用方 > 终端 > 来源 IP > 数据范围，未认证用“终端 + IP”；只削峰不排队；超限返回 429 + `Retry-After` + reason（`RATE_LIMITED` / `QUOTA_EXHAUSTED`）；禁止 5xx 或自定义数字码；具体数值走 `rate.*` 配置，改动留审计。
- **POLICY-in-01**：服务间调用的 metadata 带 `caller_service`；无用户上下文调用只能访问内部或聚合接口，禁止直查单据表。
- **POLICY-cb-01**：第三方回调走 `/callback/<channel>` 或接入层专用未鉴权路由；禁止校验用户令牌；验签后按 POLICY-idem-01 用 `transaction_id` 去重；独立限流档。
- **POLICY-open-01**：对外接口独立 `/open/v1` 前缀；认证 = AppKey + HMAC 签名 + IP 白名单；限流按 AppKey；与用户令牌完全隔离；写接口只允许上报类。
- **POLICY-open-02**：每个外部请求带 `request_id`；服务端在 {{policy:"api.idempotency.ttl"}} 内去重并回放上次结果；`/open/v1` 只增不破；签名算法变更走新版本前缀；业务 reason 与内部同一套生成。
- **POLICY-open-03**：AppKey 绑定范围；只能读自己范围内数据；写接口强制打范围；越界 403 并审计。
- **POLICY-stack-01**：不引入 API 网关产品（由接入层承担路由、鉴权前置与协议转换）与 casbin 等策略引擎（固定角色加操作级权限点已够）；埋点与错误上报走既有观测链路，不引入第三方分析 SDK 或 Sentry。

## 5 术语

- **权限点**：接口方法上声明的可判定访问许可名称，不等同于数据访问范围（scope）。
- **operation**：接入层校验权限使用的请求操作标识，与 proto 方法声明一一对应。
- **scope**：接入层根据调用方身份确定并向下游传递的数据访问范围，含身份、允许范围与过期时间。
- **idempotency_key**：调用方为单次写操作生成的幂等键；**transaction_id** 为外部系统回调去重标识；**request_id** 为开放接口外部请求幂等标识；**X-Request-Id** 为跨服务与日志链路追踪的请求 ID。
- **幂等快照**：记录一次幂等写操作结果（状态、响应体与结果码）的持久化数据；**占位**：幂等键首次到达后为并发去重建立的临时记录，完成后转为结果或释放。
- **终端**：发起 API 请求的客户端载体或实例，用于限流与调用方识别；**单据表**：业务单据对应的持久化表，接入层不得直接查询；**运维动作**：后台操作者发起的运维或管理写操作；**横切关注点**：鉴权、scope、限流、日志等由公共组件或中间件统一处理的关注点。
