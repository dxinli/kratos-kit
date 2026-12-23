# 组件：目录、安装与契约

## 组件目录与清单

组件目录内嵌在 kratos-kit（`internal/component/catalog/<name>/`），生成项目不携带、不覆盖。每个组件一个目录：

```text
internal/component/catalog/postgres/
  component.toml
  proto/postgres.proto.tmpl
  files/internal/data/postgres.go.tmpl
  seams/providers.txt.tmpl
  seams/conf-fields.txt.tmpl
  seams/config-data.yaml.tmpl
```

`component.toml` 至少声明：

- `schema`：清单格式版本；kit 不认识就报错。
- `name`、`category`（`data` / `codegen` / `client` / `contrib`）、`layers`、`requires`、`description`。
- `generator`：可选；`data` 表示数据生成能力。
- `rule_packs`：可选，组件激活的能力规则包名列表，默认 `[]`；键值必须是已知包（`service-data` / `messaging` / `interface-client` / `api-policies`），无重复。组件目录是该映射的权威；激活复合规则见 [rule-packs.md](rule-packs.md)。
- `modules`：Go 模块 path、default、min，以及可选的 `tools` 列表（该 module 内要加入 `go.mod` `tool` 指令的工具包路径，必须位于 module path 内）；库和工具共用该 module 的版本。
- `tools`：非 Go 工具名、`manager = "mise"`、带 backend 的 `spec`（如 `aqua:koalaman/shellcheck`）、default、min；禁止裸名 spec。
- `files`：`src → dst`；`dst` 相对 app 目录，kit 校验不得逃逸。
- `proto_files`：组件自有 `conf_<component>.proto`；组件只提供 message 体，kit 生成文件头。
- `proto_fields`：插入 `Data` / `Bootstrap` 的字段名、类型、固定字段号。
- `seams`：目标文件、标记名、插入模板；可选 `layers` 限定只在某些层安装（空表示组件允许的所有层，必须是组件 `layers` 的子集）。
- `dev`：可选。组件自有的项目级本地开发贡献模板（相对组件目录）：`compose` → `deploy/compose/dev/<component>.yml`、`env` → `deploy/compose/dev/<component>.env`、`script` → `deploy/compose/dev/<component>.sh`。组件只声明自身需要的服务/默认变量/钩子，preset 只选择组件，不重复定义这些事实。
- `gen`：可选。`script` 模板安装到 `script/gen.d/<component>.sh`，由 `make gen` 的通用 `gen.components` 阶段按组件名顺序执行；`files` 为 `src → dst` 的项目根文件，例如生成模板与客户端契约包清单。组件只声明自己的生成贡献，不向 layout 写死生成命令。
- `setup`：可选。`script` 模板安装到 `script/setup.d/<component>.sh`，由 `make setup` / `make tools.install` 的通用组件 setup 阶段执行，用于安装组件自有依赖（如 pnpm 依赖）。

## v1 组件目录

| 组件 | 类别 | 允许层 | requires | 生成能力 | 规则包（`rule_packs`） |
| --- | --- | --- | --- | --- | --- |
| `postgres` | data | service / admin | — | — | service-data |
| `sqlc` | codegen | service / admin | postgres | data | service-data |
| `redis` | data | service / admin / interface | — | — | service-data |
| `rocketmq` | data | service / admin | — | — | messaging |
| `grpc-client` | client | interface | — | — | interface-client |
| `client-contract` | client | interface | — | — | interface-client |
| `logging` | contrib | service / admin / interface | — | — | — |
| `tracing` | contrib | service / admin / interface | — | — | — |
| `auth` | contrib | service / admin / interface | — | — | — |

后续 Kratos contrib 或基础设施能力按同一机制扩展组件目录；当前表只列 v1 已交付的组件。组件目录仍是组件依赖（DAG / `requires`）解析的权威；preset 与 blueprint 不重复声明依赖闭包，计划与安装使用同一解析器。存在任意 `interface` 层应用时 `interface-client` 包也会因层规则激活（即使尚未安装 `grpc-client`）。

### 本地开发贡献（`dev`）

- 组件目录拥有本地开发模板：`postgres` 提供 compose 服务、默认 env 与 DSN/数据库准备脚本；`redis` 提供服务片段；`rocketmq` 提供 NameServer/Broker/Proxy 服务片段；`sqlc` 提供 goose 迁移脚本。`layout/deploy/compose/docker-compose.dev.yml` 只保留通用入口，`Makefile` 合并 `deploy/compose/dev/*.yml` 与 `*.env`，`script/deploy.sh` 通用加载 `*.env` 与 `*.sh` 钩子。
- 单一方向：preset/blueprint 选择组件 → 组件清单声明本地开发贡献 → `app component add` 按安装状态渲染到项目根 `deploy/compose/dev/<component>.{yml,env,sh}`；不修改 layout 的通用 compose 文件，也不在 preset 中另写服务或环境变量事实。
- 已有文件不覆盖；未登记组件但目标文件已存在时报错，需 `--adopt`；`--dry-run` 列出将写的项目级文件，`--check` 发现缺失时报告漂移；安装失败回滚包含这些文件。

### 生成与安装贡献（`gen` / `setup`）

- `gen.script` 安装到 `script/gen.d/<component>.sh`；`setup.script` 安装到 `script/setup.d/<component>.sh`；`gen.files` 按项目根相对路径安装。三者与 `dev` 共享同一套项目级文件安装状态：缺失创建、已有不覆盖、未登记冲突需 `--adopt`、多应用共用同一组件时内容一致复用、失败回滚、`--check` 报告缺失。
- layout 只保留通用入口：`gen.mk` 的 `gen.components` 遍历 `script/gen.d/*.sh`（顺序为组件名排序），`tools.mk` 的 `tools.install.components` 遍历 `script/setup.d/*.sh`；脚本以项目根为参数执行，不写死 `sqlc`、`client-contract`、`migrations/` 或 `clients/packages/types` 等组件事实。
- `sqlc`：`gen.script` 对含 `sqlc.yaml` 的 service/admin 应用执行 `go tool sqlc generate`；`dev.script` 同时提供迁移适用性判断（`migrations/` 存在）与 `go tool goose` 迁移钩子，layout 的 `migrate` 目标不再自己扫描 `migrations/`。
- `client-contract`：独立客户端契约组件（允许 interface 层，`rule_packs = ["interface-client"]`），`gen.files` 安装 `buf.gen.client.yaml` 与 `clients/packages/types/{package.json,pnpm-lock.yaml,.gitignore}`，`gen.script` 按 `app/interface/*` 生成 TS/OpenAPI，`setup.script` 安装 pnpm 依赖，`tools` 声明 mise 的 `protoc-gen-openapi`。规则正文仍归 `interface-client` 能力规则包（“能力包”仅指规则包，不承载文件/工具）。
- 迁移适用性与 DSN/本地依赖准备由组件钩子声明；`deploy.sh` 只做通用调度，不再硬编码 `migrations/`、`goose` 或 `_DATABASE_DSN`。


## `app component list`

- 无 `<app>`：列组件目录中的可用组件（name、category、layers、requires、description、generator、rule_packs）。这是只读目录查询，不要求项目元数据或项目目录，可在项目创建前/项目外调用（供 skill 查询组件选项）。
- 有 `<app>`：列该应用已安装组件（name、source、状态）；需要项目元数据。
- `--json` 输出同样字段。

## `app component add <app> <component>...`

### 依赖、命名与层

- 依赖按 DAG 自动解析；`sqlc` 自动带 `postgres`；循环依赖报错。
- 组件名在单个 app 内唯一；v1 只支持内置组件，外部组件安装与 `--replace` 留待外部组件协议启用后实现。
- 层限制：`postgres` / `sqlc` / `rocketmq` 只允许 service / admin；`grpc-client` / `client-contract` 只允许 interface；`redis`、`logging`、`tracing`、`auth` 在 service / admin / interface 都可以。`admin` 与 `service` 允许相同组件且安装到 `app/admin/<name>`。装配缝可声明 `layers`，只在本层安装；未声明表示组件允许的所有层。违反时报错。

### 安装状态

1. 元数据有、文件与装配缝齐全：幂等空操作。
2. 元数据有、部分缺失：只补缺失项；已存在文件（包括手改过的）不覆盖。
3. 元数据无、组件文件不存在：正常安装。
4. 元数据无、但组件文件已存在：报错；`--adopt` 只登记并补装配缝，不重写叶子文件。

### 版本与工具策略

- Go 工具版本与其所属 Go module 的版本统一，写在组件清单 `modules` 条目里；kit 在项目根 `go.mod` 写该 module 的 `require` 与 `tool` 指令，`go tool <name>` 调用，不写 `mise.toml`。库和工具共用一行 `require`，不会出现两个版本源。
- 非 Go 工具走 `mise`：组件清单 `tools` 声明工具名、`manager = "mise"`、带 backend 的 `spec`（如 `aqua:koalaman/shellcheck`）、default、min；kit 在 `mise.toml` 写精确 `spec` key，禁止裸名。
- 已有 `go.mod` / `mise.toml` 条目原样保留，不覆盖、不升级；缺失时写入默认版本；低于声明的 `min` 时报错并给出升级命令。多个组件声明同一 Go module 或 mise spec 时合并声明，默认与 min 取最高版本。
- sqlc 组件固定声明 `sqlc` 与 `goose` 两个 Go 工具（各自 module 的 `tools`），不提供关闭 goose 的开关。
- layout 不携带组件所需的工具；工具由组件安装到项目。

### 安装内容

- 按组件清单写叶子文件、`conf_<component>.proto`、共享 `conf.proto` 的 import 与字段（含首个数据组件按需创建 `Data` 消息）、`config.yaml` 的 data / clients / 组件配置段、`data.go` 装配项、`wire.go` / `main.go` / server 中间件链与构造器参数（含 `newApp` 的 `app-params` / `app-servers`）、`server.ProviderSet`、`go.mod`（require 与 tool） / `mise.toml`，以及组件声明的项目级 `deploy/compose/dev/<component>.{yml,env,sh}`、`script/gen.d/<component>.sh`、`script/setup.d/<component>.sh` 与 `gen.files`。
- `redis` 启动探测失败时释放客户端并显式忽略关闭错误（`_ = client.Close()`），避免生成项目启用 errcheck 时告警；探测成功返回客户端交由 `Data.Close` 关闭。
- `grpc-client` 只安装 Clients 壳与接缝：`conf_grpc_client.proto` 的空 `Clients` 消息、`Bootstrap` 字段 3、`configs/config.yaml` 的 `clients: {}` 根（内联空映射，YAML null 会让 required 的 `Clients` 校验失败）、`data.go` 的 `data-downstreams` 标记与 `clientsCfg *conf.Clients` 参数、`data-init` 处的 `_ = clientsCfg`（无下游时避免未使用参数告警，有下游后保留无副作用）、`wire.go` / `main.go` 接线；不装 leaf 文件、不装 `data-close`，也不手写 `clientsCfg` 的 nil 校验。它不在 `Data` 里放连接 map，也不统一关闭；强类型下游字段、适配器、连接与 endpoint 由 `gen data --downstream` 生成。

### 执行顺序、回滚与模式

- 执行顺序：内存渲染 → 快照 → 写盘与依赖/工具条目 → 工具预检 → `buf generate --path`（仅改动 proto 时）→ `go mod tidy` → `go tool wire` → `go build ./...` → 写元数据。
- 失败回滚：恢复快照、删除新建文件；外部下载与模块缓存不回滚并报告。
- 不写、不渲染、不检查 `docs/`；组件安装导致的规则包激活变化只在显式 `docs render` 时反映到消费者文档（见 [conventions.md](conventions.md)、[docs-render.md](docs-render.md)）。
- `--dry-run` 打印将写的文件、proto 字段、依赖与工具变更（`go.mod` require / tool 指令、`mise.toml` 精确 spec）；`--check` 不写，未安装或有漂移时非零退出。
- v1 不暴露 `--from`；外部组件协议见下文。

## 装配缝与配置 proto

- 共享 `conf.proto` 保留 `Bootstrap`、`Server` 与 `// kratos-kit:conf-messages` 插入点；`import` 块带 `// kratos-kit:conf-imports` 标记，`Bootstrap` 带 `// kratos-kit:bootstrap-data` 标记。`Data` 消息由首个数据组件安装时创建，带 `// kratos-kit:conf-fields` 标记；骨架期不存在。
- 每个组件配置 message 放在 `internal/conf/conf_<component>.proto`；kit 生成 `syntax` / `package` / `go_package` / imports 文件头。
- kit 在共享文件加 import 与字段行；`Bootstrap` 的字段号 1、2 保留给 `server`、`data`，组件与 `clients` 字段从 3 起；同一消息内字段号不得重复。
- 其他装配缝：`internal/data/data.go` 的 providers / data-fields / data-params / data-init / data-close；`configs/config.yaml` 的 config-data；`internal/conf/helpers.go` 的 conf-helpers（组件派生方法追加到单文件，不新建 `*_helper.go`）；`internal/conf/conf_grpc_client.proto` 的 clients-fields；`internal/conf/conf.proto` 的 bootstrap-data（共享 Data 字段）、bootstrap-fields（组件自己的 `Bootstrap` 字段）与 conf-messages（共享消息创建）；`internal/data/data.go` 的 data-downstreams（`Data` 内的下游适配器字段）；`cmd/wire.go` / `cmd/main.go` 的 wire 参数与组合根；service / admin `cmd/main.go` 的 `app-params`（`newApp` 参数列表）与 `app-servers`（`kratos.Server(...)` 调用），供 MQ 等需要进程生命周期的组件传输挂入；`server/grpc.go` / `http.go` 的 `server-params`（构造器参数）、`middleware-tracing` / `middleware-logging` / `middleware-auth`（中间件槽位），以及 `server/server.go` 的 `server-providers`（ProviderSet 条目）。
- seam 可声明 `layers`，安装与 `app list --check` 都只处理当前 app 层适用的 seam；service / admin 与 interface 的 server 文件不同，组件为每个目标各声明一条 seam，`grpc.go` 的 seam 层为 `service` / `admin`，`http.go` 的 seam 层为 `interface`。
- 所有装配缝都是追加式的：标记位于它扩展的构造内部，片段行插在标记之后；三个 `middleware-*` 槽位在骨架中固定顺序，组件只往自己的槽位追加，因此链顺序不依赖安装先后。`config-data` 在根键缺失时创建根键（`config-data-root` 指令选择 `data` / `clients` / `auth` / `tracing` 等根）并在根内放标记。片段已应用（每个非指令、非空行都已出现）时跳过，因此多组件可叠加在同一文件、重跑幂等。`app list --check` 会渲染片段并与目标内容比较，删掉中间件/字段行会报漂移，而不只是检查标记是否存在。
- 标记之外的内容不由组件修改；安装失败时恢复快照、删除本次新建文件并报告未回滚的外部工具缓存。

## 数据组件启动契约

postgres、redis、rocketmq、grpc-client 共用：

- 配置：必填字符串用 `string.min_len = 1`，必填 message 段用 `required = true`，数值用 `gte` / `lte`，跨字段用 message CEL。`Bootstrap.Validate()` 在 `wireApp` 之前执行；生成代码不写 nil / 空值检查，也不用 `> 0` / `!= ""` 作“未设置”哨兵——可选语义用 proto3 `optional` 的 presence。
- 构造：组件构造函数返回可用句柄或 error；禁止 `(nil, nil)`、nil 句柄与 typed-nil 进接口。构造成功的句柄必须可直接使用。
- 连通性：同步存储（postgres、redis）启动探测，失败即退出；MQ 消费者启动即连/订阅，失败即启动失败，MQ 生产者配置启动校验、首次 `Publish` 才按首个 topic 构造并启动 v5 客户端（连接或端点解析错误在 `Publish` 暴露并下次重试）；客户端（grpc-client 的下游适配器）可惰性连接。模式写进组件文档。
- 禁用态：v1 不支持“装了但禁用”；需要就安装，不需要就不安装。某个依赖允许运行期不可用，用惰性客户端，不用空配置。
- 默认值：非敏感地址可使用本地默认；DSN、凭据、密钥由环境变量提供，YAML 中可留空占位，启动时缺少有效值即校验失败。

## 中间件组件契约

logging、tracing、auth 共用：

- 中间件不是组件；组件通过服务端装配缝安装中间件，用户只看到 `logging` / `tracing` / `auth`。
- 槽位与顺序固定为 `// kratos-kit:middleware-tracing` → `// kratos-kit:middleware-logging` → `// kratos-kit:middleware-auth`，位于 `recovery.Recovery()` 与 `validationMiddleware()` 之间；组件只在自己的槽位追加一行中间件调用，不重排核心中间件。
- 构造器参数放在 `// kratos-kit:server-params` 之后；组件配置走 `Bootstrap` 字段 + `config-data` 根 + `wire-params` / `composition-root`，不需要改 `message Server`。需要 provider 生命周期的组件（tracing）把构造器加到 `// kratos-kit:server-providers`，cleanup 由 wire 管理。
- `logging`：`logging.Server(logger)`，复用 main 的 `*slog.Logger`，无配置；通过 `server-params` 与 `middleware-logging` 装配缝接入。
- `auth`：JWT HS256，`auth.secret` 必填并由 `${AUTH_SECRET:}` 注入；可选 `issuer`；`grpc.health.v1.Health/*` 与 `grpc.reflection.*` 始终放行，额外前缀用 `auth.skip_prefixes`。claims 通过 contrib `jwt.FromContext` 读取。
- `tracing`：OTLP gRPC exporter + OTel SDK TracerProvider，配置 `tracing.service_name`（必填）、`endpoint`、`insecure`、`sample_ratio`；provider 由 wire 在 `wireApp` 的依赖图里构造，cleanup 由 wire 调用；`sample_ratio` / `insecure` 用 YAML 字面量，因为默认 resolver 不做环境变量类型转换。
- 配置段：`auth:`、`tracing:` 为根级 key，与 `data:` / `clients:` 并列；`auth.secret`、`tracing.service_name` 缺失时由 `Bootstrap.Validate()` 在启动阶段报错。

## MQ 组件契约（v1 为 `rocketmq`）

- 一 broker 一组件：`rocketmq` 为 category `data`、允许 service / admin、无 requires、无 generator；模块 `github.com/apache/rocketmq-clients/golang/v5`（default `v5.1.4`，min `v5.1.2`），连 RocketMQ 5.x gRPC Proxy 端点；不引入 v2 客户端与多 broker 抽象层。v1 只做 RocketMQ，其他 broker 以后各自成组件。
- 配置：`conf_rocketmq.proto` 提供 `message RocketMQ { endpoint / access_key / access_secret 必填 min_len = 1；namespace 可选 }`；`Data` 字段 `RocketMQ rocketmq = 3`，`config.yaml` 为 `data.rocketmq`，用 `${DATA_ROCKETMQ_*:}` 从 `<EnvPrefix>_DATA_ROCKETMQ_*` 注入；不暴露客户端调优项；不支持“装了但禁用”。
- 消息信封：消息体为 JSON 信封（`id`、`type`、`version`、`occurred_at`、`request_id`、`trace_id`、`content_type`、`payload`）；`payload` 在 JSON 中始终是负载字节的 base64 字符串（protobuf 与 JSON 两种 `content_type` 相同），`content_type` 说明 base64 解码后的字节如何解释：默认 `application/protobuf` 为 protobuf 二进制，也支持 `application/json` 的 protojson 字节；组件提供 `NewEnvelope` / `Marshal` / `UnmarshalTo` 助手；`Envelope.ID` 用于消费端幂等。
- 生产者：`Data` 的同包字段 `d.rocketmq` 暴露 `Publish(ctx, topic, tag, key, env)`；配置在启动校验中验证，v5 客户端在首次 `Publish` 才按首个 topic 构造并 `Start()`（v5 无 topic 的 `Start()` 在代理不可达时会一直等待 settings），endpoint 解析或连接失败在 `Publish` 返回 error 且下次调用重建客户端重试；`Close` 只在已启动时 `GracefulStop`。业务在 `biz` 定义端口，在 `internal/data` 写薄适配器调用它。
- 消费者：组件安装 `internal/data/rocketmq.go`，提供实现 Kratos `transport.Server` 的 `*data.RocketMQConsumer`；通过 service / admin `cmd/main.go` 的 `app-params` / `app-servers` 装配缝注册进 `newApp` 的 `kratos.Server(...)`；每个订阅 `RocketMQSubscription{Group, Topic, Tag, Handler func(ctx, *Envelope) error}`，同 group 共用一条 PushConsumer 按 topic 路由；构造期校验 Group/Topic/Tag 非空、Handler 非 nil、同 group 内 topic 不重复；handler error 记 slog 并返回 `FAILURE` 交 broker 重投，nil ack；`Start(ctx)` 连接/订阅失败即启动失败；`Stop(ctx)` 取消 ctx 并 `GracefulStop`。
- 订阅桩：组件只写一次 `internal/data/rocketmq_handlers.go`，内含导出用户桩 `NewRocketMQSubscriptions(...) []RocketMQSubscription`（wire 生成在 `cmd` 包，跨包只能引用导出标识符）；经 `providers` 缝把它登记进 `data.ProviderSet`；用户直接给该函数加 biz usecase 参数由 wire 自动注入，已存在的桩文件不被覆盖。
- 能力边界：只提供标准同步发送与 push 消费；不提供异步发送、延迟消息、FIFO、事务消息、SimpleConsumer；不做 outbox、事件契约生成或 `gen` 命令；组件的本地 RocketMQ 5.x（含 NameServer / Broker / gRPC Proxy，代理暴露 `8081`）服务片段由组件 `dev.compose` 安装到 `deploy/compose/dev/rocketmq.yml`，layout 只保留通用 compose 入口。组件声明 `rule_packs = ["messaging"]`，安装后显式 `docs render` 才会把 messaging 规则写入消费者项目。

## 外部组件

v1 不启用外部组件安装：不暴露 `--from`，只读内置组件目录。`component.toml` 的 `schema`、`source` / `ref` / `commit` 元数据字段、seam 协议先定好，启用时是增量。

启用门槛（全部满足）：

1. 受信来源：allowlist，或签名 commit/tag + 钉死 commit。
2. 安装到 staging，强制 diff 审查，显式 `--apply` 才写项目。
3. 禁止 hooks 与外部生成器；只允许清单、模板、依赖与装配缝声明。
4. 路径逃逸校验：只允许 app 目录、`deploy/docker/<app>.Dockerfile`、`deploy/compose/services/<app>.yml`、`deploy/compose/dev/<component>.*`、`script/gen.d/<component>.sh`、`script/setup.d/<component>.sh`、声明且不逃逸的 `gen.files` 目标与 modules/tools 结构化修改（外部组件启用后生效）。

沙箱/签名只解决来源与安装进程隔离，不能证明生成的 Go 代码安全；真正的闸门是 allowlist + diff 审查 + 代码 review。
