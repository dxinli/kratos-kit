# CLAUDE.md

仓库根入口。需求见 `docs/REQUIREMENTS.md`，术语见 `GLOSSARY.md`，布局决策见 `docs/adr/`。

## 开始工作前

1. 读 `docs/REQUIREMENTS.md`（命令、输入输出、测试、验收）。
2. 读 `GLOSSARY.md`（元数据、组件、装配缝、数据单元、应用骨架、Compose 片段、注解等）。
3. 遵守下面的硬约束；与需求冲突时先改需求，再改代码。

## 硬约束

- 模块 `github.com/dxinli/kratos-kit`；CLI 用 `cobra` + `pflag`。
- 布局：根 `main.go` 拥有命令树与 `execute` 接缝；命令实现统一放 `internal/command/<domain>`（`project`、`app`、`gen`），命令包导出 `NewCommand(...)`（依赖作为参数，不保留 `NewCommandWith`），`RunE` 通过 `cmd.OutOrStdout()` / `cmd.ErrOrStderr()` 取输出流。`internal/command/**` 中不含 `internal` 段的包是命令节点，必须恰好导出一个 `NewCommand(...)`；命令子树私有的工具/资源放 `<子树>/internal/<name>`（Go internal 可见性，如 `internal/command/app/new/internal/templates`）；共享领域工具放顶层 `internal/<concept>`，不得 import `internal/command/**`。有子命令的组包按 kratos `cmd/kratos/internal/proto` 拆子包：组包只放 `NewCommand(...)`（默认 `RunE` 为 `cmd.Help()`）并 `AddCommand`，每个叶子命令一个子包（`internal/command/app/new`、`internal/command/app/list`、`internal/command/app/component/{list,add}`、`internal/command/gen/{data,proto,api}`、`internal/command/project/{new,init}`）。`package new` / `package init` 合法，父包用别名导入。共享代码按概念命名（`internal/meta`、`internal/component`、`internal/apppath`、`internal/layout`、`internal/rewrite`、`internal/proto`、`internal/repo`、`internal/crudproto`），出现第二个调用方再抽；不建 `internal/cli`、`internal/pkg`。
- 模板与组件契约：应用模板内嵌在 `internal/command/app/new/internal/templates`，按 `app/`、`api/`、`compose/`、`docker/` 输出根组织，`app/` 用 base + layer 叠加；组件目录内嵌在 `internal/component/catalog/<name>/`，由 `component.toml` + 模板 + proto message + 装配缝片段组成。路径与内容都用 `text/template` 渲染；layout 不携带模板与组件工具；项目不覆盖模板。外部组件协议保留，v1 不暴露 `--from`。
- 应用模板与生成代码面向 Kratos v3：import `github.com/go-kratos/kratos/v3`，日志用 `log/slog`；模板与生成项目的 v3 依赖保持一致。
- 命令：`project new`、`project init`、`app new`、`app list`、`app component list/add`、`gen data <app>`、`gen proto <app>`、`gen api <app>`；应用名全局唯一，`gen` 不接受 `--layer`；`gen` 的旧层开关（`--service/--server/--biz/--data`）不使用。
- 元数据：项目根 `kratos-kit.toml`，顶层 `schema = 1`；kit 是唯一写入者，人/agent 只读。记录 project（name/layout/ref/commit）与 app（name/layer/port/image）及 `[[app.component]]`（name/source）；不记录 module、env_prefix、时间戳或依赖版本。`project new` 排除 layout 自带元数据；`project init` 为已有项目写元数据，元数据已存在时拒绝，`--reconcile` 只补缺失的 app 条目并保留已有条目；写命令成功后才写元数据，失败回滚。
- 组件：v1 内置 `postgres`、`sqlc`、`redis`、`rocketmq`、`grpc-client`、`logging`、`tracing`、`auth`；`sqlc` 依赖 `postgres`；`postgres` / `sqlc` / `rocketmq` 只允许 service，`grpc-client` 只允许 interface，`redis` / `logging` / `tracing` / `auth` 两层都可。用户只看到一层组件；声明 `generator = "data"` 的组件供 `gen data` 分派；新数据后端（如 ent）随 kratos-kit 发布，不靠纯模板实现。`grpc-client` 只装客户端壳与接缝：`conf_grpc_client.proto` 空 `Clients`、`Bootstrap` 字段 3、`clients` 根、`data-downstreams` 标记、`clientsCfg *conf.Clients` 参数与 wire/main；`Data` 不得用 map 存连接。强类型下游字段、适配器与 endpoint 由 `gen data --downstream` 生成，按 RPC service 命名（`StoreService` → `store.go` / `storeRepo` / `store`），同名升级为 `<downstream>_<service>.go`；每个适配器独占连接并自己关闭。
- 中间件组件：中间件本身不是组件；`logging` / `tracing` / `auth` 通过 server 装配缝安装。核心固定 `recovery` → `validation`，三层组件按骨架槽位 `middleware-tracing` → `middleware-logging` → `middleware-auth` 插入，顺序不随安装先后变化。构造器参数写在 `// kratos-kit:server-params` 之后；tracing 用 `// kratos-kit:server-providers` 把 `observability.NewTracerProvider` 加进 `server.ProviderSet`，cleanup 归 wire。auth 是 JWT HS256，`auth.secret` 必填并由 `${AUTH_SECRET:}` 注入，`grpc.health.v1.Health/*` 与 `grpc.reflection.*` 始终放行；tracing 是 OTLP gRPC + OTel SDK，配置 `tracing.service_name` / `endpoint` / `insecure` / `sample_ratio`。seam 可声明 `layers`，安装与 `app list --check` 都按层过滤；`--check` 渲染片段，不只看 marker。
- 组件安装：只允许修改声明的装配缝；依赖与工具版本以 `go.mod` / `mise.toml` 为准，已有条目不改、不升级，缺失才写默认版本，低于声明的 `min_version` 报错。Go 工具走 `go-tool`：版本并入所属 `modules` 条目的 `default` / `min`，kit 写 `go.mod` 的 `require` + `tool` 指令，调用走 `go tool <name>`；非 Go 工具走 `mise`：`tools` 声明 `name`、`manager = "mise"` 与带 backend 的 `spec`，kit 写精确 `spec` key，禁止裸名。多组件声明同一工具时合并，默认与 min 取最高。sqlc 组件固定声明 `sqlc` 与 `goose` 两个 Go 工具。安装四态：齐全幂等、缺项补齐、全新安装、已有文件但未登记报错（`--adopt` 只登记并补装配缝）。顺序为渲染 → 快照 → 写盘 → buf → wire → tidy → build → 写元数据；失败回滚。
- 配置 proto：共享 `internal/conf/conf.proto` 保留 `Bootstrap` / `Server` 与 `conf-imports` / `conf-messages` / `bootstrap-data` 标记；`Data` 消息与 `Data data = 2` 由首个声明 Data 字段的数据组件安装时按需创建（`conf-fields` 随消息出现），骨架期没有 Data 类型。每个组件一个 `conf_<component>.proto`，组件只写 message 体，kit 生成文件头并维护 import 与字段号。`Bootstrap` 的 1、2 保留给 `server`、`data`，组件与 `clients` 字段从 3 起；同一消息内字段号不得重复。`Data data = 2` 与组件消息字段标 `required = true`：启动配置校验只由 `Bootstrap.Validate()` 的 protovalidate 规则完成，`data-init` 片段、组件构造函数与下游适配器不手写 nil / 空值校验，直接使用校验后的配置。
- MQ 组件（v1 仅 `rocketmq`，详见 `docs/adr/0010-mq-component.md`）：一 broker 一组件，不引入多 broker 抽象层或 `tx7do/kratos-transport`（仅支持 Kratos v2）；客户端 `github.com/apache/rocketmq-clients/golang/v5` 连 5.x gRPC Proxy 端点。配置为 `Data.RocketMQ` 字段 3（`data.rocketmq`）：`endpoint` / `access_key` / `access_secret` 必填 `min_len = 1`，`namespace` 可选（空为默认），凭据经 `${DATA_ROCKETMQ_*:}` 注入。消息信封是消息体里的 JSON（`id` / `type` / `version` / `occurred_at` / `request_id` / `trace_id` / `content_type` / `payload`）；`payload` 在 JSON 中始终是负载字节的 base64 字符串，`content_type` 说明解码后的字节如何解释（默认 `application/protobuf` 为 protobuf 二进制，也支持 `application/json` 的 protojson 字节）。消费者实现 Kratos `transport.Server`（`*data.RocketMQConsumer`），经 service `cmd/main.go` 的 `app-params` / `app-servers` 装配缝挂入 `newApp` 的 `kratos.Server(...)`；订阅由只写一次的用户桩 `internal/data/rocketmq_handlers.go` 的导出函数 `NewRocketMQSubscriptions(...) []RocketMQSubscription` 提供（wire 生成在 `cmd` 包只能引用导出标识符；用户直接给该函数加 biz usecase 参数，wire 自动注入）并经 `providers` 缝登记，按 `Group` 聚合消费者、按 `Topic` 路由，handler error 交 broker 重投；消费者 `Start` 连通失败即启动失败；生产者配置在启动校验中验证，v5 客户端在首次 `Publish` 才按首个 topic 构造并 `Start`，endpoint 解析或连接失败在 `Publish` 返回 error 且下次调用重建客户端重试，`Close` 只在已启动时 `GracefulStop`。只做标准同步发送与 push 消费，不做 outbox、事件契约生成、异步/延迟/FIFO/事务消息，也不改 layout dev compose。
- 数据组件启动契约（postgres、redis、rocketmq、grpc-client）：必填配置只由组件 `conf_<component>.proto` 的 protovalidate 规则校验（字符串 `string.min_len = 1`、message `required`、数值 `gte` / `lte`、跨字段 message CEL），`Bootstrap.Validate()` 在 wire 之前失败，生成代码直接使用校验后的值，不用 `> 0` / `!= ""` 作“未设置”哨兵（可选语义用 proto3 `optional`）；组件构造函数返回可用句柄或 error，禁止 `(nil, nil)`、nil 句柄与 typed-nil 进接口；连通性按组件声明（同步存储启动探测，客户端可惰性），v1 不支持“装了但禁用”，不用的组件不安装。详见 `docs/adr/0006-data-component-startup-contract.md`。
- 配置环境变量：`main.go` 用 `env.NewSource("<EnvPrefix>_")`，kratos 去掉前缀与一个可选下划线后得到的 key（下划线不转点）才是 config.yaml 里 `${KEY:default}` 的 key；真实环境变量是 `<EnvPrefix>_<KEY>`。如环境变量 `FULFILLMENT_DATABASE_DSN` 对应 `source: "${DATABASE_DSN:}"`。
- `project new` / `project init` 的 `--layout` 可选：缺省使用仓库根 `layout/` 的内建 layout（只含工程骨架与工具配置，不含参考应用/`api/`契约/生成 TS；独立嵌套 module，`go:embed` 快照在 `internal/layout/builtin.tar.gz`，变更 `layout/` 后运行 `go generate ./internal/layout`），元数据记 `layout = "builtin"`；显式 `--layout`（本地路径或 git URL）覆盖内建；`--ref` 只用于外部 git URL layout。`app new` 的 `--image-prefix` 默认 module 最后一段；`EnvPrefix` 由 `<name>` 派生（大写，`-` → `_`）。
- `--table` / `--downstream` / `--repo` / `--proto` 用 `StringSlice`；`--all` 与显式列表互斥；`--dry-run` / `--check` 互斥；`app component add` 支持 `--adopt`。
- 文件级归属，不是目录级：
  - app new 拥有核心骨架、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile`、元数据 app 条目与初始编译产物；不生成 Data/DB/sqlc/migrations。
  - 组件拥有 `internal/data/<component>.go`、`internal/data/rocketmq_handlers.go`（只写一次的用户订阅桩）、`internal/server/<component>.go`（logging / auth / tracing 的中间件工厂）、`internal/observability/<component>.go`、`internal/conf/conf_<component>.proto`、共享 conf/config 的装配项（含按需创建的 `Data` 消息与 grpc-client 的 `Clients` 壳、auth/tracing 的 `Bootstrap` 字段与 config 根）、`internal/data/data.go` / `wire.go` / `main.go` / server 装配缝（`server-params` / `server-providers` / `middleware-*` / `app-params` / `app-servers`）、`go.mod` / `mise.toml` 条目。
  - data 拥有 `biz/repo.go`、`internal/data/<table>.go`、`internal/data/<service>.go`、`internal/data/queries/*.sql`、`internal/data/data.go` 的 ProviderSet 条目；表实现与 data.go 同包（wire 同包引用，避免跨包循环）；下游模式追加 `Clients` 下游 message/字段、endpoint 与 `Data` 的强类型字段/适配器条目，不使用连接 map。
  - api 契约拥有 `api/<app>/v1/*.proto`，由 `gen proto` 写入；api 链路拥有 `biz/<service>.go`、`service/<service>.go`、`server/*`、`biz/biz.go`、`service/service.go`，由 `gen api` 写入。
  - 编译产物（`conf.pb.go`、`*.pb.go`、`wire_gen.go`）由 `gen api` / `app component add` / `gen data` 下游跑 buf / wire 生成并纳入回滚；不再固定归 app new。`gen proto` 只写 proto 源码，不跑工具；`*.pb.go` 由随后的 `gen api` 生成。
  - gen proto 与 gen api 都不写 `data/`，不写 conf/config；data 不写 api 文件。
- `project new` 排除 `app/**`、`api/**`（只保留 `app/README.md`、`api/README.md` 目录说明）、`deploy/compose/services/**`、`tools/kratos-kit/templates/**`、`kratos-kit.toml`、`*.pb.go`、`clients/packages/types/src/gen/**`、`docs/openapi/openapi.yaml`；生成空目录。
- `app new` 生成核心骨架、conf（仅 Server；不含 Data 消息，`Data data = 2` 与 data 段由数据组件安装）、config（仅 server）、最小 `internal/data/data.go` 装配缝、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile`、元数据条目与本单元编译产物；不生成 Data/DB/sqlc/migrations/queries；占位 `Ping`；不接受组件参数。
- 应用骨架以 `app new` 模板（`internal/command/app/new/internal/templates`）为准，形态与 Kratos layout 一致：`conf.proto` 用扁平 `ServerGRPC` / `ServerHTTP`；`Bootstrap.Validate()` 用 protovalidate；server 用 conf getter + 层 timeout 方法 + `recovery` / `validation` 中间件，多行构造器末尾带 `// kratos-kit:server-params`，中间件链预留 `middleware-tracing` / `middleware-logging` / `middleware-auth` 槽位，`server.go` 的 ProviderSet 带 `// kratos-kit:server-providers`，不做 nil 兜底；占位 proto 为 `service <PascalName>`、`string msg`，并生成纯枚举 `api/<name>/v1/error_reason.proto`（`ErrorReason` 含 `<ENV_PREFIX>_UNSPECIFIED = 0`，只登记客户端会按 reason 分支的业务拒绝）；service/usecase 文件为 `<name>.go`；`Makefile` 是 `include ../../../Makefile.svc`。两层的 `conf.proto` 都带 `bootstrap-fields`；`Database` 消息、CEL 与 `ConnLifetime()` 由 postgres 组件添加；`ConnLifetime()` 经 `conf-helpers` 装配缝追加到骨架的 `internal/conf/helpers.go`，helper 保持单文件，不按组件新建 `*_helper.go`；`Data` 消息与 `Data data = 2` 由首个数据组件按需创建；service `cmd/main.go` 的 `newApp` 参数列表带 `app-params` 标记、`kratos.Server(...)` 调用内带 `app-servers` 标记，供 MQ 消费者挂入。
- Dockerfile：`deploy/docker/<name>.Dockerfile`，构建上下文项目根；golang 构建 + alpine 运行，service 带 `grpc-health-probe`，interface 带 `curl`，非 root，`EXPOSE` 端口；Compose 片段含 `build:`。
- `app new` / `app component add` / `gen data` 下游 / `gen api` 用项目级 `buf.gen.config.yaml` / `buf.gen.yaml` 加 `--path` 生成编译产物，不引入 app 专用 buf 模板；不更新 buf 配置；interface 的 TS/OpenAPI 由 layout 的 `buf.gen.client.yaml` 按 `app/interface/*` 生成。
- data 的 schema：sqlc 读 migrations（dummy query + `models.go`）；迁移是单文件 goose（`00001_init.sql` 式命名，`-- +goose Up` / `-- +goose Down` 同文件，不拆 `.up.sql` / `.down.sql`），表名扫 Up 段的 `CREATE TABLE`；不接 PG、不用 `pg_query_go`。`migrations/`、`sqlc.yaml`、`internal/data/queries/` 由 `app component add sqlc` 创建；`gen data` 不创建 `sqlc.yaml`；`gen data` 通过 `go tool sqlc generate` 运行 sqlc，goose 同为 sqlc 组件安装的 Go 工具。
- 主键约定：`id` 或 `<单数表名>_id`；整数 identity / uuid 用 DB 默认，text 由调用方给；时间统一 `*time.Time`；enum 先按 string。
- `biz/repo.go` 追加式生成：只追加缺失的结构体、接口、方法；不覆盖已有声明；手写类型可直接写在 `repo.go`，不建 `repo_custom.go`。
- 注解 `// repo: Interface.Method`：有注解生成 service → usecase → Repo 调用链；无注解出 TODO 骨架；注解目标不存在直接报错。
- `gen proto <app> --all` 为 `biz/repo.go` 中没有对应 proto service 的 Repo 生成标准 CRUD proto；`--repo <Name>...` 只处理指定 Repo；存在性按 proto service 判定，create-only，已有 proto 永不改写；不跑 buf/wire/build。`gen api <app> --all` 只处理已有 proto，没有 proto 时报错提示先跑 `gen proto`；`--proto` 只处理指定文件；`gen api` 的 service 构造器参数插在 `// kratos-kit:server-params` 之前（组件中间件参数留在标记后），改装配缝后跑 buf + wire。
- 批量 `gen data <app> --all`、`gen proto <app> --all`、`gen api <app> --all`：按表/Repo/service 排序；只补缺失；不覆盖已有实现；`app component add` 同样追加式、幂等。
- 复杂业务只出可编译骨架，不生成业务逻辑。
- 外部组件：v1 不暴露 `--from`；`source/ref/commit` 字段与协议保留；启用门槛见 ADR-0003（受信来源、钉死 commit、staging diff + 显式 apply、禁止 hooks/外部生成器、路径校验）。
- 本地诊断（提交前必跑，不接入 CI 门禁）：`gofmt -l .` 输出为空；`go vet ./...` 通过；`gopls check $(git ls-files '*.go')` 无 warning（新增代码不得留下 `writestring`、SA4000 等 gopls 默认分析器告警；用 `gopls check -severity=hint $(git ls-files '*.go')` 审视拼接、循环、现代化等性能建议）；`golangci-lint run --max-same-issues=0 --max-issues-per-linter=0 ./...` 0 issues（errcheck / staticcheck / unused 等；不加参数会按同类上限隐藏问题）；`go test -race ./...` 无竞态。性能敏感路径用 `go test -bench=. -benchmem -run=^$` 或 pprof 对比，避免循环内字符串拼接与多余分配。
- 布局/架构决策写 `docs/adr/`；需求变更改 `docs/REQUIREMENTS.md`，术语变更改 `GLOSSARY.md`，约束变更改本文件。

## Agent skills

### Issue tracker

Issues and specs live as GitHub issues in `dxinli/kratos-kit`. See `docs/agents/issue-tracker.md`.

### Triage labels

Five canonical triage roles mapped to `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root `GLOSSARY.md` plus `docs/adr/`. See `docs/agents/domain.md`.
</content>
