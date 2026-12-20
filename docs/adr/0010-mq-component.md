# MQ 组件与 RocketMQ 接入

layout 把 RocketMQ 定为领域事件传输（PG outbox、至少一次投递）；kratos-kit 需要可安装的 MQ 组件。Kratos v3 没有官方 MQ 集成，社区 `tx7do/kratos-transport` 只支持 Kratos v2，需要在 broker 抽象、客户端、消息契约与生命周期装配上做出取舍。

## 决策

1. **一 broker 一组件**：v1 只做 `rocketmq`（category `data`，允许 `service` / `admin`，与 `admin` 复用 `service` 模板的模型一致）；不做多 broker 抽象层，也不依赖 `tx7do/kratos-transport`（会把 Kratos v2 拉进 v3 项目，且默认 codec 静默回退 `gob`）。只借鉴其 `transport.Server` + 注册订阅的形状。
2. **客户端**：`github.com/apache/rocketmq-clients/golang/v5`（default `v5.1.4`，min `v5.1.2`），连接 RocketMQ 5.x 的 gRPC Proxy 端点；不使用 v2 remoting 客户端（最新 tag v2.1.2 停在 2023-08，泄漏/shutdown 修复只在 master），不引入 cgo。
3. **配置**：`Data` 字段 `RocketMQ rocketmq = 3`，config 根为 `data.rocketmq`；`endpoint`、`access_key`、`access_secret` 必填（`string.min_len = 1`），`namespace` 可选（空为默认命名空间）；凭据经 `${DATA_ROCKETMQ_*:}` 从环境变量注入。v1 不暴露超时/线程数/批量等调优项，不用“空凭据不签名”的可选语义。
4. **消息信封**：消息体是 JSON 信封，固定字段 `id`、`type`、`version`、`occurred_at`、`request_id`、`trace_id`、`content_type`、`payload`；`payload` 在 JSON 中始终是负载字节的 base64 字符串，`content_type` 说明 base64 解码后的字节如何解释：默认 `application/protobuf` 为 protobuf 二进制，`application/json` 为 protojson 字节；由 data 包助手生成与解码。
5. **消费者生命周期**：消费者实现 Kratos `transport.Server`（`*data.RocketMQConsumer`），经 service / admin `cmd/main.go` 新增的 `app-params`（`newApp` 参数列表）与 `app-servers`（`kratos.Server(...)` 调用）装配缝挂入；订阅由只写一次的**用户桩** `internal/data/rocketmq_handlers.go` 的导出函数 `NewRocketMQSubscriptions(...) []RocketMQSubscription` 提供并经 `providers` 缝登记进 `data.ProviderSet`（wire 生成在 `cmd` 包，跨包只能引用导出标识符，因此桩必须导出）；需要 biz usecase 时直接在该函数参数里声明。每个订阅带 `Group` / `Topic` / `Tag` / `Handler func(ctx context.Context, env *Envelope) error`；启动期校验非空、handler 非 nil、同 group 内 topic 不重复；handler 返回 error 时记日志并返回 broker `FAILURE`（重投/最终 DLQ），nil 则 ack。
6. **连通性**：消费者 `Start(ctx)` 连接/订阅失败即启动失败（`app.Run` 失败退出）；生产者配置仅由启动校验检查，v5 客户端在首次 `Publish` 才按首个 topic 构造并 `Start()`（v5 无 topic 的 `Start()` 在代理不可达时会一直等待 settings），endpoint 解析或启动错误在 `Publish` 返回 error 且下次调用重建客户端重试；`Close` 只在已启动时 `GracefulStop`，符合 ADR-0006。
7. **能力边界**：只暴露标准同步发送 + push 消费；不暴露异步发送、延迟消息、FIFO message group、事务消息、SimpleConsumer；不做 outbox、事件契约生成或 `gen` 命令。业务在 `biz` 手写端口接口，在 `internal/data` 写薄适配器调用 `d.rocketmq.Publish(ctx, topic, tag, key, env)`；消费 handler 在 data 里解码后调用 biz usecase。
8. **基础设施**：组件不修改 layout 的 `docker-compose.dev.yml`；内建 layout 的 dev compose 提供本地 RocketMQ 5.x（含 NameServer / Broker / gRPC Proxy，代理暴露 `8081`），云端 RocketMQ 由部署环境提供。

## Considered Options

- **依赖 `tx7do/kratos-transport`**：只支持 Kratos v2，模块依赖 `github.com/go-kratos/kratos/v2`，与 v3 项目并存会拉入 v2；默认 codec 回退 `gob`；被否决。
- **统一 `mq` 组件 + driver 抽象**：配置字段、依赖与消息模型（RocketMQ tag/key、Kafka partition、NATS subject）差异大，抽象会丢失 broker 特性，也与现有 `postgres` / `redis` 组件模型不一致；被否决。
- **v2 remoting 客户端**：连 NameServer、兼容 4.x，但最新 tag 停在 2023，修复只在 master，组件版本策略无法干净表达；被否决。
- **元数据放 RocketMQ message properties + body 放原始 protobuf**：依赖 broker 属性，未来换 broker 要重定义约定；被否决。
- **组件自带 proto 信封**：需要扩展清单 `proto_files` 只限 conf 的模型并新增 proto 生成链路；被否决。
- **消费者生命周期放在 `internal/data`**：Kratos 不监督裸 goroutine，启动失败不可见；被否决。
- **配置挂 `Bootstrap` 根字段**：MQ 是出站数据依赖，`Data` 组件模型更一致；被否决。
- **第一版一起做 PG outbox**：与 postgres/sqlc 事务和 relay 语义耦合，范围过大，应作为独立组件/后续迭代；被否决。

## Consequences

- service 应用模板（`admin` 复用）的 `cmd/main.go` 新增 `app-params` / `app-servers` 两个装配缝；golden 与 `app list --check` 测试同步更新。
- 组件目录新增 `rocketmq`：`internal/data/rocketmq.go`（组件拥有）、`internal/data/rocketmq_handlers.go`（只写一次的用户桩）、`internal/conf/conf_rocketmq.proto`；`Data` 字段号 3。
- 安装组件后启动必须提供 `data.rocketmq` 配置与凭据；消费者启动即连 broker，broker 不可用则启动失败；生产者配置在启动校验中验证，首次 `Publish` 才构造并启动 v5 客户端，连接错误在 `Publish` 暴露并下次重试。
- v5 模块要求 grpc ≥ v1.72，低于 `app new` 基线 v1.85，由 MVS 解决；不覆盖已有依赖版本。
- 内建 layout 的 dev compose 提供 RocketMQ 5.x（NameServer / Broker / Proxy），本地可直接跑使用 `rocketmq` 组件的服务；本地代理默认不启用 ACL，组件配置仍要求非空 `access_key` / `access_secret`。
- 后续 broker 组件（kafka / nats）按同一模式各自一份，不共享运行时抽象。

**Status**: accepted (2026-12-18)。修订 2026-12-20：内建 layout 的 dev compose 提供本地 RocketMQ 5.x（含 gRPC Proxy），组件安装仍不修改 dev compose。关联 ADR-0003、ADR-0006、ADR-0008。