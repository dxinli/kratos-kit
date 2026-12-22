# 能力规则包：messaging

本文件约束 RocketMQ 组件、消息信封、outbox 投递、生产者与消费者生命周期、订阅桩、重试与幂等；条目编号稳定。

## 1 RocketMQ 组件与信封

- **MQ-comp-01**：RocketMQ 一 broker 一组件：`rocketmq` 为 category `data`、允许 service / admin、无 requires、无 generator；模块 `github.com/apache/rocketmq-clients/golang/v5`（min `v5.1.2`）连接 RocketMQ 5.x gRPC Proxy 端点；不引入 v2 客户端、多 broker 抽象层或 `tx7do/kratos-transport`。
- **MQ-comp-02**：`conf_rocketmq.proto` 提供 `message RocketMQ { endpoint / access_key / access_secret 必填 min_len = 1；namespace 可选 }`；`Data` 字段 `RocketMQ rocketmq = 3`，`config.yaml` 为 `data.rocketmq`，用 `${DATA_ROCKETMQ_*:}` 从 `<EnvPrefix>_DATA_ROCKETMQ_*` 注入；不暴露客户端调优项；不支持“装了但禁用”。
- **MQ-comp-03**：消息信封为 JSON：字段 `id`、`type`、`version`、`occurred_at`、`request_id`、`trace_id`、`content_type`、`payload`；`payload` 在 JSON 中始终是负载字节的 base64 字符串，`content_type` 说明 base64 解码后字节的解释方式：默认 `application/protobuf` 为 protobuf 二进制，`application/json` 为 protojson 字节；使用组件提供的 `NewEnvelope` / `Marshal` / `UnmarshalTo` 助手；`Envelope.ID` 用于消费端幂等。

## 2 生产者与消费者

- **MQ-prod-01**：生产者通过 `Data` 的同包字段 `d.rocketmq` 暴露 `Publish(ctx, topic, tag, key, env)`；配置在启动校验中验证；v5 客户端在首次 `Publish` 才按首个 topic 构造并 `Start()`（v5 无 topic 的 `Start()` 在代理不可达时等待 settings）；endpoint 解析或连接失败在 `Publish` 返回 error 且下次调用重建客户端重试；`Close` 只在已启动时 `GracefulStop`。
- **MQ-prod-02**：业务在 `biz` 定义端口接口，在 `internal/data` 写薄适配器调用 `d.rocketmq.Publish`；不在 `biz` 或 `service` 直接依赖 RocketMQ 客户端。
- **MQ-cons-01**：消费者组件安装 `internal/data/rocketmq.go`，提供实现 Kratos `transport.Server` 的 `*data.RocketMQConsumer`；经 service / admin `cmd/main.go` 的 `app-params` / `app-servers` 装配缝注册进 `newApp` 的 `kratos.Server(...)`。
- **MQ-cons-02**：每条订阅 `RocketMQSubscription{Group, Topic, Tag, Handler func(ctx, *Envelope) error}`，同 group 共用一条 PushConsumer 按 topic 路由并应用 tag 过滤；构造期校验 Group/Topic/Tag 非空、Handler 非 nil、同 group 内 topic 不重复；`Start(ctx)` 连接或订阅失败即启动失败并回收已启动消费者；`Stop(ctx)` 取消 ctx 并 `GracefulStop`；handler error 记 slog 并返回 `FAILURE` 交 broker 重投，nil ack；空订阅为空操作。
- **MQ-cons-03**：订阅桩 `internal/data/rocketmq_handlers.go` 只写一次、不覆盖，内含导出的用户桩 `NewRocketMQSubscriptions(...) []RocketMQSubscription`（wire 生成在 `cmd` 包，跨包只能引用导出标识符）；经 `providers` 缝登记进 `data.ProviderSet`；用户直接给该函数加 biz usecase 参数由 wire 自动注入。
- **MQ-scope-01**：只提供标准同步发送与 push 消费；不提供异步发送、延迟消息、FIFO、事务消息、SimpleConsumer；不做事件契约生成或 `gen` 命令。

## 3 outbox、重试与幂等

- **MQ-outbox-01**：领域事件与业务状态在同一数据库事务内写入 outbox 表（PG outbox），再由异步发布器投递到 RocketMQ；投递语义为至少一次，发布器失败后重试。
- **MQ-outbox-02**：消费端必须以 `Envelope.ID`（或业务唯一键）幂等处理重复投递；重试与幂等去重状态持久化，不依赖内存。
- **MQ-outbox-03**：outbox 表与业务表属于同一领域服务数据权威；跨服务不直接读其他服务的 outbox 或业务表，只经 gRPC 契约。
- **MQ-retry-01**：handler 返回 error 时记日志并返回 broker `FAILURE` 触发重投，重试耗尽进入 DLQ；幂等处理保证同一条消息多次投递结果一致。
- **MQ-test-01**：消息信封编解码（protobuf 与 JSON，payload 在 JSON 中均为 base64）、订阅校验与按 group 聚合、消费者 `Start` 失败传播、生产者惰性构造与失败重试、`app-params` / `app-servers` 缝合与订阅桩不覆盖均有单元测试覆盖。
