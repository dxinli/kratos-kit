# kratos-kit 代码生成工具需求

## 1. 目标

在本仓库实现 `kratos-kit`，模块 `github.com/dxinli/kratos-kit`，使用 `cobra` + `pflag`。

提供四类能力：

- 新项目 / 新应用骨架：`project new`、`app new`。
- 项目登记与组件：`project init`、`app list`、`app component list/add`。
- 数据层、契约与 API 层代码生成：`gen data`、`gen proto`、`gen api`。
- 组件以模板形式随 kit 发布；外部组件协议保留，v1 不启用。

生成器只处理可推导的简单 CRUD；复杂业务（join、聚合、多下游组合）生成可编译骨架，业务逻辑手写。

## 2. 非目标

- 不生成复杂业务逻辑。
- ADR 只记录布局/架构决策；术语变更只改 `GLOSSARY.md`。
- 本阶段不接入 CI 门禁。
- `app new` 不执行项目级 `make gen`，只生成自己单元的编译产物。
- 项目骨架默认来自 kratos-kit 仓库内的内建 layout；外部 `--layout` 可选覆盖。
- v1 不支持 `app component remove`、项目级模板覆盖、外部组件安装（不暴露 `--from`）。
- 不维护组件版本清单；依赖与工具版本以 `go.mod` / `mise.toml` 为准。
- 应用骨架模板与组件目录内嵌在 kratos-kit；layout 不携带应用模板与组件工具。

## 3. 命令与输入输出

### 3.0 命令语法

```text
kratos-kit project new <dir> [--layout <path|url>] [--ref <ref>] --module <path> [--name <project>] [--env-prefix <PREFIX>]
kratos-kit project init [--layout <path|url>] [--ref <ref>] [--reconcile]
kratos-kit app new <name> --service|--admin|--interface [--grpc-port 9000|--http-port 8080] [--image-prefix <prefix>]
kratos-kit app list [--json] [--check]
kratos-kit app component list [<app>] [--json]
kratos-kit app component add <app> <component>... [--adopt] [--dry-run|--check]

kratos-kit gen data <app> \
  (--all | --table <t>... | --downstream <app>.<RpcService>...) \
  [--dry-run|--check]

kratos-kit gen proto <app> \
  (--all | --repo <Name>...) \
  [--dry-run|--check]

kratos-kit gen api <app> \
  (--all | --proto <path>...) \
  [--dry-run|--check]
```

- `project init` 在已有项目写元数据；`kratos-kit.toml` 已存在时报错，除非给 `--reconcile`：后者只补扫缺失的 app 条目，保留已有 project/app/组件条目，元数据不存在时反而报错。
- `app list` / `app component list` 只读；`--check` 只读并做漂移检查。
- `app component add` 的位置参数是应用名 + 一个或多个组件；依赖按 DAG 自动解析，按顺序安装；重复执行幂等。
- `gen data` / `gen proto` / `gen api` 是子命令；`gen --service/--server/--biz/--data` 层开关注销。
- `<app>` 必填且全局唯一；按 `app/service/<app>` / `app/admin/<app>` / `app/interface/<app>` 定位，命中不止一个时报错；不接受 `--layer`。
- `app new <name>` 的 `<name>` 全局唯一；目标 `app/<layer>/<name>`、`api/<name>`、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile` 任一存在即失败。
- `app new` 的 `--service` / `--admin` / `--interface` 三选一且必填；同时给出或都不给报错。
- `--table` / `--downstream` / `--repo` / `--proto` 用 `StringSlice`：可重复、可逗号分隔。
- `--all` 与显式列表互斥；interface 的 data 没有 `--all`，必须给 `--downstream`；`gen proto` 只适用于 service / admin 应用。
- `--dry-run` 只打印计划；`--check` 不写，漂移时非零退出。二者互斥。
- `--adopt` 只用于 `app component add`：登记已有安装并补装配缝，不重写叶子文件。
- `gen data` / `gen proto` / `gen api` 的 `Long` 与 `Example` 必须说明生成的是数据层 / 契约 / API 层，并给出 `--all`、`--table` / `--downstream`、`--repo`、`--proto` 示例。
- 命令包布局（组包 + 每个子命令一个子包）见 `docs/adr/0001-cli-layout.md`；本节只管用户可见语法，不重复包树。

### 3.1 项目元数据

- 文件：项目根 `kratos-kit.toml`，TOML，顶层 `schema = 1`。
- 权威性：kit 是唯一写入者；人/agent 只读。手工编辑不受支持；下一次 kit 写入会规范化为 kit 生成的形式，读命令校验并报错而不是猜测。
- 字段：

  ```toml
  schema = 1

  [project]
  name = "xianke"
  layout = "../xianke/layout"   # 本地路径相对项目根；git URL 原样；内建为 "builtin"
  # ref = "main"                # 仅 git URL
  # commit = "..."              # 仅 git URL，解析后记录

  [[app]]
  name = "fulfillment"
  layer = "service"
  port = 9004
  image = "layout/fulfillment"

  [[app.component]]
  name = "postgres"
  source = "embedded"
  ```

- `module` 不记录，`go.mod` 是权威；`env_prefix` 不记录，由 name 派生。
- 不写时间戳；`components` 是表数组，v1 只写 `source = "embedded"`，为外部组件保留 `source` / `ref` / `commit`。
- 不记录组件版本与依赖版本；版本以 `go.mod` / `mise.toml` 为准。
- `layer` 取值为 `service`、`admin`、`interface`；`admin` 与 `service` 除目录与层名外行为完全一致，`project init` 默认端口同为 9000。
- 不单独记录中间件：`recovery` / `validation` 是核心固定项，其他中间件由组件代表。
- 写入时机：`project new` 成功后写项目元数据；`app new` / `app component add` 成功后追加或更新；失败回滚，元数据最后写。
- `project new` 排除 layout 自带的 `kratos-kit.toml`，始终写自己的一份。
- 除 `project new` 与 `project init` 外，读写 app 的命令（`app new`、`app list`、`app component`、`gen data`、`gen proto`、`gen api`）在元数据缺失时报错并提示先运行 `project init`；这些命令不自动创建元数据。
- `app list --check` 的漂移定义见 3.5。

### 3.2 project new

- 输入：`--layout`（可选；缺省用内建 layout，显式给本地路径或 git URL + `--ref` 时覆盖）、`--module`（必填）、`--name`（默认目标目录名）、`--env-prefix`（默认 name 大写）。
- 输出：复制 layout 的 tracked 文件（内建 layout 复制其全部模板文件），并改写模块路径、项目名、环境前缀；写 `kratos-kit.toml`。
- 内建 layout 位于 kratos-kit 仓库根 `layout/`，保留自己的 `go.mod` 作为独立嵌套 module；kit 把它的快照通过 `go:embed` 编进二进制，`layout/` 变更后运行 `go generate ./internal/layout` 更新快照。内建 layout 只保留工程骨架与工具配置，不携带参考应用、`api/` 契约或生成 TS；应用骨架与契约由 `app new` 生成，项目输出中的 `api/`、`app/` 只保留 README 目录说明，`deploy/compose/services/` 为空目录。
- 排除：
  - `.git`、`_output`、`.tmp`
  - `app/**`、`api/**`（保留 `README.md` 目录说明，其余排除；无文件时生成空目录）
  - `deploy/compose/services/**`（生成空目录）
  - `tools/kratos-kit/templates/**`
  - `kratos-kit.toml`（layout 自带的元数据不复制）
  - `*.pb.go`、`clients/packages/types/src/gen/**`、`docs/openapi/openapi.yaml`
- 目标目录必须为空（或只含 `.git`）；不自动 `git init`；不自动执行 `make setup` / `make gen`。
- 应用骨架模板与组件目录内嵌在 kratos-kit；layout 不携带它们，也不携带组件所需的工具。
- 项目基线依赖：layout 的 `go.mod` 承载 Go 版本 / toolchain、项目级 `tool` 指令（`protoc-gen-go`、`protoc-gen-go-grpc`、`protoc-gen-go-http`、`wire`）及其固定版本，由 `project new` 随 `go.mod` 复制并改写 module，不携带应用运行库。应用骨架与生成代码直接需要的运行库基线（Kratos v3、grpc、protobuf、protovalidate、genproto API、wire 等）随 `app new` 发布：`app new` 向项目 `go.mod` 补写缺失的 `require`（已有条目保留版本），生成后执行 `go mod tidy` 再运行 wire。组件声明依赖由 `app component add` 写入；传递依赖由 `go mod tidy` 维护，不在 layout 中显式固定。
- 项目骨架：`api/`、`app/` 只带 README 目录说明，`deploy/compose/services/` 为空；应用单元、Compose 片段与 Dockerfile 由 `app new` 生成。
- `--ref` 仅用于外部 git URL layout；内建 layout 或本地路径传 `--ref` 报错。
- layout 路径表示：内建写 `layout = "builtin"` 且不写 `ref` / `commit`；外部本地路径存相对项目根、正斜杠；git URL 存 URL + `ref` + 解析后的 `commit`。

### 3.3 `project init`

- 输入：可选的 `--layout` / `--ref`；未给 `--layout` 时记录内建 layout。
- 行为：从 cwd 向上最近的 `go.mod` 找项目根；扫描 `app/service/*`、`app/admin/*`、`app/interface/*` 与各 `configs/config.yaml`，写 `kratos-kit.toml`。
- 端口：从 `configs/config.yaml` 的 `server.grpc.address` / `server.http.address` 取最后一段；缺失时 service 用 9000、interface 用 8080。
- image：从 `deploy/compose/services/<name>.yml` 的 `image:` 取；缺失时用 `<module 最后一段>/<name>`。
- `--layout` 显式给出外部 layout 时按 `project new` 相同规则解析并记录；未给时写 `layout = "builtin"`；`--ref` 只用于外部 git URL。
- 组件先留空；用户之后用 `app component add --adopt` 登记已有安装。
- 不修改代码、不跑 buf / wire。
- 元数据已存在时报错。
- `--reconcile`：仅用于元数据已存在的项目，补扫 `app/<layer>/*` 并追加缺失的 app 条目；保留 project 条目和已有 app/组件条目，不更新端口/image，不猜组件，不删除条目。与 `--layout` / `--ref` 互斥。没有缺失条目时不写文件。app 同名但层不同时报错。

### 3.4 `app new`

- 输入：`<name>`、`--service` / `--admin` / `--interface` 三选一、端口参数、`--image-prefix`（默认 module 最后一段）。
  - service 与 admin 只用 `--grpc-port`（默认 9000），interface 只用 `--http-port`（默认 8080）；显式传入无关标志报错。
  - `--admin` 复用 `service` 模板与全部生成行为（端口、conf/server/data、Dockerfile、Compose、gRPC 健康检查、组件与 gen 流程都与 service 相同），仅输出目录为 `app/admin/<name>`、元数据 `layer = "admin"`；除 `app/admin` 路径与层名外，生成内容与 service 一致。
  - 项目根为从 cwd 向上最近的 `go.mod` 目录；`Module` 从它读；`EnvPrefix` 由 `<name>` 派生（大写，`-` → `_`）。
- 输出：一个应用单元的核心骨架（admin 输出到 `app/admin/<name>`，其余同 service；下文 `app/<layer>/<name>` 对三层通用）：
  - `Makefile`
  - `cmd/main.go`、`cmd/wire.go`
  - `configs/config.yaml`
  - `internal/conf/`（`conf.proto`、`doc.go`、`validate.go`、`helpers.go`）
  - `internal/server/`
  - `internal/service/`
  - `internal/biz/`
  - `internal/data/data.go`（最小装配缝）
  - `api/<name>/v1/<name>.proto`
  - `api/<name>/v1/error_reason.proto`
  - `deploy/compose/services/<name>.yml`
  - `deploy/docker/<name>.Dockerfile`
  - 本单元编译产物：`internal/conf/conf.pb.go`、`api/<name>/v1/*.pb.go`、`cmd/wire_gen.go`
  - `kratos-kit.toml` 中的 app 条目（components 为空）
- 依赖与生成顺序：向项目 `go.mod` 补写缺失的应用骨架运行库基线 `require`（已有条目原样保留），然后按 conf → api → `go mod tidy` → wire 顺序生成编译产物；失败时回滚本次创建的文件与 `go.mod` / `go.sum` / 元数据变更。
- **不生成**：`Data` / `Database` 配置字段、pgx 数据层、`migrations/`、`sqlc.yaml`、`internal/data/queries/`。这些由 `app component add` 安装。
- `conf.proto`：
  - `Bootstrap { Server server = 1; }`；`Server` 按层是扁平 `ServerGRPC` / `ServerHTTP`。`app new` 不写 `Data` 消息、`Data data = 2` 或 `Clients`。
  - 共享文件带 `// kratos-kit:conf-imports`、`// kratos-kit:bootstrap-data`、`// kratos-kit:bootstrap-fields`、`// kratos-kit:conf-messages` 标记；各层都有 `bootstrap-fields`，组件（如 auth / tracing / grpc-client）可追加自己的 `Bootstrap` 字段；`conf-messages` 是共享消息的插入点，骨架期没有 Data 类型。
  - 首个声明 `Data` 字段的数据组件（postgres / redis / rocketmq）安装时，kit 在 `conf-messages` 处创建 `message Data { // kratos-kit:conf-fields }`，在 `bootstrap-data` 处写入 `Data data = 2 [(buf.validate.field).required = true]`，随后写入该组件的字段与 `config.yaml` 的 `data:` 段；后续数据组件只追加字段。interface 的 `Clients` 由 `grpc-client` 组件作为 `Bootstrap` 字段 3 添加，config 仍是根级 `clients:`。
  - 消息形状与 `app new` 骨架模板一致（`Data` 字段与配置段由组件补齐）；`Bootstrap.Validate()` 用 protovalidate；CEL 规则由组件安装时添加。
  - 配置段与字段同源：没有数据组件时 `Bootstrap` 不引用 `Data`，`config.yaml` 也没有 `data:`；首个数据组件同时创建消息、字段与 `data:` 段。启动参数校验全部由 `Bootstrap.Validate()` 的 protovalidate 规则完成：`Data data = 2` 与组件消息字段标 `required = true`，字段值用 proto 规则；缺少 `data:` 段时启动即报校验错误。生成代码（`data-init` 片段、组件的构造函数、下游适配器）不手写 nil / 空值校验，直接使用校验后的配置。
- `configs/config.yaml`：只含 `server`；不含 `data`。数据配置由组件安装。
- `internal/conf/helpers.go`：只提供层的 timeout 方法（service / admin `ServerGRPC.GRPCTimeout()`，interface `ServerHTTP.HTTPTimeout()`）；`Database.ConnLifetime()` 由 postgres 组件在 `// kratos-kit:conf-helpers` 标记处追加到同一文件，helper 不按组件拆文件。
- `internal/server`：从 conf getter 取传输配置，调用层 timeout 方法，错误直接 `panic`；核心中间件固定为 `recovery.Recovery()` → `validationMiddleware()`，`validationMiddleware()` 定义在模板生成的 `internal/server/validation.go`（app new 拥有，不再依赖 layout 的 `pkg/validation`），中间件链里预留 `// kratos-kit:middleware-tracing`、`// kratos-kit:middleware-logging`、`// kratos-kit:middleware-auth` 三个槽位，组件按该顺序插入；构造器是多行签名，参数列表末尾带 `// kratos-kit:server-params`，`server.go` 的 `ProviderSet` 带 `// kratos-kit:server-providers`；不做 nil 兜底分支。interface 的 `/healthz` 用 `srv.HandleFunc` 返回 200。
- `internal/data/data.go`：最小、与组件无关的装配缝：
  - `Data` 结构体、`NewData`、`Close`、`ProviderSet`；
  - 带 `// kratos-kit:data-fields`、`// kratos-kit:data-params`、`// kratos-kit:providers` 等标记；
  - 不含 pgx、conf.Data、下游连接。
- `cmd/wire.go`：`wireApp(*conf.Server, *slog.Logger)`，包含 `server.ProviderSet`、`data.ProviderSet`、`biz.ProviderSet`、`service.ProviderSet`；不传 `*conf.Data`。组件安装时通过标记追加参数。
- `cmd/main.go`（service / admin）：`newApp` 参数列表带 `// kratos-kit:app-params` 标记、`kratos.Server(...)` 调用内带 `// kratos-kit:app-servers` 标记，供 MQ 等需要进程生命周期的组件把 `transport.Server` 挂入 `kratos.App`；标记之外保持骨架形态。
- 占位契约：`service <PascalName>` + `rpc Ping(PingRequest) returns (PingResponse)`；`PingRequest` / `PingResponse` 各含 `string msg`，service 回显 `msg`；interface 的 RPC 带 `google.api.http GET /v1/<name>/ping`，service / admin 不带；生成 `proto → server → service → biz` 的最小链路；service 命名为应用名，Go 侧为 `<PascalName>Service` / `<PascalName>Usecase`，文件为 `internal/service/<name>.go` / `internal/biz/<name>.go`，各层都嵌入生成的 `Unimplemented<PascalName>Server`。
- 错误契约：生成纯枚举文件 `api/<name>/v1/error_reason.proto`（`enum ErrorReason`，含 `<ENV_PREFIX>_UNSPECIFIED = 0`），只登记客户端会按 reason 分支的业务拒绝；注释按层说明领域服务与接入层（BFF）的错误归属及错误守卫用法，值只增不改名、编号不复用。
- `Makefile`：`include ../../../Makefile.svc`。
- Dockerfile 与 Compose：
  - `deploy/docker/<name>.Dockerfile`：多阶段；构建阶段用 `golang:<go.mod 的 go 版本>`，`CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/<name> ./app/<layer>/<name>/cmd`；运行阶段 `alpine:3.20` + `ca-certificates`，service / admin 放 `grpc-health-probe`，interface 装 `curl`；非 root；`EXPOSE` 端口。
  - Compose 片段：镜像 `<image-prefix>/<name>:dev`，service / admin 用 `<grpc-port>`，interface 用 `<http-port>`，`restart: unless-stopped`，healthcheck 与现有 layout 一致；增加 `build: { context: ../../.., dockerfile: deploy/docker/<name>.Dockerfile }`。
- 编译产物用项目级 `buf.gen.config.yaml` / `buf.gen.yaml` 加 `--path` 生成，不引入 app 专用 buf 模板；不更新 buf 配置；interface 的 TS/OpenAPI 由 layout 的 `buf.gen.client.yaml` 按 `app/interface/*` 生成。
- 模板先渲染到内存并 gofmt，成功后才写盘；`buf` / `wire` 预检；生成失败删除本次创建的文件/目录。
- 应用名全局唯一；目标任一输出根已存在即失败。
- 成功后打印 App、Layer、Path、Image、Port、生成物与 Next steps（`make build` / `make run`）；不提示手工维护 `types`。
- 不自动执行 `make gen`。
- 不接受组件参数；组件通过 `app component add` 安装。

### 3.5 `app list`

- 输出表格：`NAME`、`LAYER`、`PORT`、`COMPONENTS`、`PATH`。
- `--json`：数组，元素含 `name`、`layer`、`port`、`image`、`components`（`{name, source}`）、`path`。
- `--check`：只读，检查登记表 ↔ 文件系统的结构一致性，任一漂移非零退出：
  - 元数据里的 app 目录不存在；
  - 目录存在但元数据没有登记；
  - 元数据里的组件缺文件或缺装配缝标记；
  - 元数据引用了组件目录里已不存在的组件；
  - 目录里存在组件的特征文件但元数据没有登记该组件：只报告漂移并提示 `app component add <app> <component> --adopt`，不自动登记。
- 不比较 `port` / `image` 与 `config.yaml` / Compose 片段里的值。
- 旧项目豁免：`conf.proto` 没有任何 `kratos-kit:` 标记的应用视为 v1 项目（`--adopt` 登记），`--check` 不检查其组件文件与装配缝，只检查 app 目录与组件名是否仍存在。

### 3.6 `app component`

v1 组件目录：

| 组件 | 类别 | 允许层 | requires | 生成能力 |
| --- | --- | --- | --- | --- |
| `postgres` | data | service / admin | — | — |
| `sqlc` | codegen | service / admin | postgres | data |
| `redis` | data | service / admin / interface | — | — |
| `rocketmq` | data | service / admin | — | — |
| `grpc-client` | client | interface | — | — |
| `logging` | contrib | service / admin / interface | — | — |
| `tracing` | contrib | service / admin / interface | — | — |
| `auth` | contrib | service / admin / interface | — | — |

Kratos contrib 继续按同一机制加入（registry、metrics、auth 的更多方案、error-tracking 等）。

`app component list`：

- 无 `<app>`：列组件目录中的可用组件（name、category、layers、requires、description、generator）。
- 有 `<app>`：列该应用已安装组件（name、source、状态）。
- `--json` 输出同样字段。

`app component add <app> <component>...`：

- 依赖按 DAG 自动解析；`sqlc` 自动带 `postgres`；循环依赖报错。
- 组件名在单个 app 内唯一；v1 只有内置组件，不允许与内置同名；外部组件启用后才评估 `--replace`。
- 层限制：`postgres` / `sqlc` / `rocketmq` 只允许 service / admin；`grpc-client` 只允许 interface；`redis`、`logging`、`tracing`、`auth` 在 service / admin / interface 都可以。`admin` 与 `service` 允许相同组件且安装到 `app/admin/<name>`。装配缝可声明 `layers`，只在本层安装；未声明表示组件允许的所有层。违反时报错。
- 安装状态：
  1. 元数据有、文件与装配缝齐全：幂等空操作。
  2. 元数据有、部分缺失：只补缺失项；已存在文件（包括手改过的）不覆盖。
  3. 元数据无、组件文件不存在：正常安装。
  4. 元数据无、但组件文件已存在：报错；`--adopt` 只登记并补装配缝，不重写叶子文件。
- 版本与工具策略：
  - Go 工具走 `go-tool`：工具版本与其所属 Go module 的版本统一，写在组件清单 `modules` 条目里；kit 在项目根 `go.mod` 写该 module 的 `require` 与 `tool` 指令，`go tool <name>` 调用，不写 `mise.toml`。库和工具共用一行 `require`，不会出现两个版本源。
  - 非 Go 工具走 `mise`：组件清单 `tools` 声明工具名、`manager = "mise"`、带 backend 的 `spec`（如 `aqua:koalaman/shellcheck`）、default、min；kit 在 `mise.toml` 写精确 `spec` key，禁止裸名。
  - 已有 `go.mod` / `mise.toml` 条目原样保留，不覆盖、不升级；缺失时写入默认版本；低于声明的 `min` 时报错并给出升级命令。多个组件声明同一 Go module 或 mise spec 时合并声明，默认与 min 取最高版本。
  - sqlc 组件固定声明 `sqlc` 与 `goose` 两个 Go 工具（各自 module 的 `tools`），不提供关闭 goose 的开关。
  - layout 不携带组件所需的工具；工具由组件安装到项目。
- 安装内容：按组件清单写叶子文件、`conf_<component>.proto`、共享 `conf.proto` 的 import 与字段（含首个数据组件按需创建 `Data` 消息）、`config.yaml` 的 data / clients / 组件配置段、`data.go` 装配项、`wire.go` / `main.go` / server 中间件链与构造器参数（含 `newApp` 的 `app-params` / `app-servers`）、`server.ProviderSet`、`go.mod`（require 与 tool） / `mise.toml`。
- `grpc-client` 只安装 Clients 壳与接缝：`conf_grpc_client.proto` 的空 `Clients` 消息、`Bootstrap` 字段 3、`configs/config.yaml` 的 `clients: {}` 根（内联空映射，YAML null 会让 required 的 `Clients` 校验失败）、`data.go` 的 `data-downstreams` 标记与 `clientsCfg *conf.Clients` 参数、`wire.go` / `main.go` 接线；不装 leaf 文件、不装 `data-close`，也不手写 `clientsCfg` 的 nil 校验。它不在 `Data` 里放连接 map，也不统一关闭；强类型下游字段、适配器、连接与 endpoint 由 `gen data --downstream` 生成。
- 执行顺序：内存渲染 → 快照 → 写盘 → `buf generate --path`（如改 proto）→ `go tool wire` → `go mod tidy` → `go build ./...` → 写元数据。
- 失败回滚：恢复快照、删除新建文件；外部下载与模块缓存不回滚并报告。
- `--dry-run` 打印将写的文件、proto 字段、依赖与工具变更（`go.mod` require / tool 指令、`mise.toml` 精确 spec）；`--check` 不写，未安装或有漂移时非零退出，并校验组件声明的工具确实存在且版本不低于 `min`。
- v1 不暴露 `--from`；外部组件协议见 4.3。

**数据组件启动契约**（postgres、redis、rocketmq、grpc-client 共用，详见 ADR-0006）：

- 配置：必填字符串用 `string.min_len = 1`，必填 message 段用 `required = true`，数值用 `gte` / `lte`，跨字段用 message CEL。`Bootstrap.Validate()` 在 `wireApp` 之前执行；生成代码不写 nil / 空值检查，也不用 `> 0` / `!= ""` 作“未设置”哨兵——可选语义用 proto3 `optional` 的 presence。
- 构造：组件构造函数返回可用句柄或 error；禁止 `(nil, nil)`、nil 句柄与 typed-nil 进接口。构造成功的句柄必须可直接使用。
- 连通性：同步存储（postgres、redis）启动探测，失败即退出；MQ 消费者启动即连/订阅，失败即启动失败，MQ 生产者配置启动校验、首次 `Publish` 才按首个 topic 构造并启动 v5 客户端（连接或端点解析错误在 `Publish` 暴露并下次重试）；客户端（grpc-client 的下游适配器）可惰性连接。模式写进组件文档。
- 禁用态：v1 不支持“装了但禁用”；需要就安装，不需要就不安装。某个依赖允许运行期不可用，用惰性客户端，不用空配置。
- 默认值：非敏感地址可有本地默认；DSN、凭据、密钥由环境变量提供，YAML 留空默认，显式空值也失败，不做静默回落。

**中间件组件契约**（logging、tracing、auth 共用，详见 ADR-0008）：

- 中间件不是组件；组件通过服务端装配缝安装中间件，用户只看到 `logging` / `tracing` / `auth`。
- 槽位与顺序固定为 `// kratos-kit:middleware-tracing` → `// kratos-kit:middleware-logging` → `// kratos-kit:middleware-auth`，位于 `recovery.Recovery()` 与 `validationMiddleware()` 之间；组件只在自己的槽位追加一行中间件调用，不重排核心中间件。
- 构造器参数放在 `// kratos-kit:server-params` 之后；组件配置走 `Bootstrap` 字段 + `config-data` 根 + `wire-params` / `composition-root`，不需要改 `message Server`。需要 provider 生命周期的组件（tracing）把构造器加到 `// kratos-kit:server-providers`，cleanup 由 wire 管理。
- `logging`：`logging.Server(logger)`，复用 main 的 `*slog.Logger`，无配置。
- `auth`：JWT HS256，`auth.secret` 必填并由 `${AUTH_SECRET:}` 注入；可选 `issuer`；`grpc.health.v1.Health/*` 与 `grpc.reflection.*` 始终放行，额外前缀用 `auth.skip_prefixes`。claims 通过 contrib `jwt.FromContext` 读取。
- `tracing`：OTLP gRPC exporter + OTel SDK TracerProvider，配置 `tracing.service_name`（必填）、`endpoint`、`insecure`、`sample_ratio`；provider 由 wire 在 `wireApp` 的依赖图里构造，cleanup 由 wire 调用；`sample_ratio` / `insecure` 用 YAML 字面量，因为默认 resolver 不做环境变量类型转换。
- 配置段：`auth:`、`tracing:` 为根级 key，与 `data:` / `clients:` 并列；`auth.secret`、`tracing.service_name` 缺失时由 `Bootstrap.Validate()` 在启动阶段报错。

**MQ 组件契约**（v1 为 `rocketmq`，详见 ADR-0010）：

- 一 broker 一组件：`rocketmq` 为 category `data`、允许 service / admin、无 requires、无 generator；模块 `github.com/apache/rocketmq-clients/golang/v5`（default `v5.1.4`，min `v5.1.2`），连 RocketMQ 5.x gRPC Proxy 端点；不引入 v2 客户端与多 broker 抽象层。v1 只做 RocketMQ，其他 broker 以后各自成组件。
- 配置：`conf_rocketmq.proto` 提供 `message RocketMQ { endpoint / access_key / access_secret 必填 min_len = 1；namespace 可选 }`；`Data` 字段 `RocketMQ rocketmq = 3`，`config.yaml` 为 `data.rocketmq`，用 `${DATA_ROCKETMQ_*:}` 从 `<EnvPrefix>_DATA_ROCKETMQ_*` 注入；不暴露客户端调优项；不支持“装了但禁用”。
- 消息信封：消息体为 JSON 信封（`id`、`type`、`version`、`occurred_at`、`request_id`、`trace_id`、`content_type`、`payload`）；`payload` 在 JSON 中始终是负载字节的 base64 字符串（protobuf 与 JSON 两种 `content_type` 相同），`content_type` 说明 base64 解码后的字节如何解释：默认 `application/protobuf` 为 protobuf 二进制，也支持 `application/json` 的 protojson 字节；组件提供 `NewEnvelope` / `Marshal` / `UnmarshalTo` 助手；`Envelope.ID` 用于消费端幂等。
- 生产者：`Data` 的同包字段 `d.rocketmq` 暴露 `Publish(ctx, topic, tag, key, env)`；配置在启动校验中验证，v5 客户端在首次 `Publish` 才按首个 topic 构造并 `Start()`（v5 无 topic 的 `Start()` 在代理不可达时会一直等待 settings），endpoint 解析或连接失败在 `Publish` 返回 error 且下次调用重建客户端重试；`Close` 只在已启动时 `GracefulStop`。业务在 `biz` 定义端口，在 `internal/data` 写薄适配器调用它。
- 消费者：组件安装 `internal/data/rocketmq.go`，提供实现 Kratos `transport.Server` 的 `*data.RocketMQConsumer`；通过 service / admin `cmd/main.go` 的 `app-params` / `app-servers` 装配缝注册进 `newApp` 的 `kratos.Server(...)`；每个订阅 `RocketMQSubscription{Group, Topic, Tag, Handler func(ctx, *Envelope) error}`，同 group 共用一条 PushConsumer 按 topic 路由；构造期校验 Group/Topic/Tag 非空、Handler 非 nil、同 group 内 topic 不重复；handler error 记 slog 并返回 `FAILURE` 交 broker 重投，nil ack；`Start(ctx)` 连接/订阅失败即启动失败；`Stop(ctx)` 取消 ctx 并 `GracefulStop`。
- 订阅桩：组件只写一次 `internal/data/rocketmq_handlers.go`，内含导出用户桩 `NewRocketMQSubscriptions(...) []RocketMQSubscription`（wire 生成在 `cmd` 包，跨包只能引用导出标识符）；经 `providers` 缝把它登记进 `data.ProviderSet`；用户直接给该函数加 biz usecase 参数由 wire 自动注入，已存在的桩文件不被覆盖。
- 能力边界：只提供标准同步发送与 push 消费；不提供异步发送、延迟消息、FIFO、事务消息、SimpleConsumer；不做 outbox、事件契约生成或 `gen` 命令；不修改 layout 的 dev compose。

### 3.7 `gen data`

data 生成按组件分派：

- 必须已安装一个声明 `generator = "data"` 的组件（v1 是 `sqlc`），且其依赖（`postgres`）已安装；否则报错并打印确切的 `app component add` 命令。
- 找不到或找到多个数据生成组件都报错。
- 组件已经安装数据相关 conf/config；`gen data` 表模式不修改 `conf.proto` / `config.yaml`。

**schema 读取（service / admin 应用）**

- 用 sqlc 读 `migrations/*.sql`：工具生成临时 `sqlc.yaml`，`schema` 指向 migrations，`queries` 放一个 dummy `SELECT 1`，开 `emit_pointers_for_null_types`，通过 `go tool sqlc generate` 运行。
- 迁移文件是单文件 goose 格式：`<5 位序号>_<topic>.sql`（如 `00001_init.sql`、`00002_stores.sql`），`-- +goose Up` 与 `-- +goose Down` 写在同一个文件，不拆成 `.up.sql` / `.down.sql`；kit 只读 Up 段，sqlc 识别 goose 注解后只按 Up 建 schema。`migrations/`、`sqlc.yaml`、`internal/data/queries/` 由 `app component add sqlc` 创建；表迁移由人编写。`gen data` 不创建 `sqlc.yaml`。旧项目的 `.up.sql` 文件仍可读取，`.down.sql` 跳过。
- 表名从 migrations 的 `CREATE TABLE` 扫描；列、Go 类型、可空性从临时生成的 `models.go` 读取。
- 不引入 `pg_query_go`、不连接 PG。
- 不符合约定的表（复合主键、找不到主键）直接报错，Repo 手写。

**主键与类型约定**

- 主键：`id`，或 `<单数表名>_id`（如 `stores` → `store_id`）；找不到或有多个主键 → 报错。
- 主键默认值按类型：
  - `int32/int64`（identity）→ 省略，用 DB 默认；
  - `pgtype.UUID` / uuid → 假定 DB 默认，省略；
  - `string` → 调用方在请求里给。
- 时间列统一映射为 `*time.Time`；proto 用 `google.protobuf.Timestamp`。
- enum 先按 `string` 映射；复杂枚举手写。
- 类型映射：

  | sqlc / PG | 领域类型 |
  | --- | --- |
  | `string` / `int32` / `int64` / `bool` | 同型 |
  | `pgtype.Timestamptz` | `*time.Time` |
  | `pgtype.UUID` | `string` |
  | `pgtype.Numeric` | `string` |
  | 可空标量 | `*T` |
  | enum | `string` |

**service / admin 输入与输出**

- 输入：`<app>`；`--all` 或 `--table <t>...`。
- 输出，按表：
  - `biz/repo.go`：领域结构体 + Repo 接口
  - `internal/data/<table>.go`：完整 CRUD 实现（与 data.go 同包，wire 的 ProviderSet 同包引用，避免跨包循环）
  - `internal/data/queries/<table>.sql`：sqlc 查询
  - `internal/data/data.go`：数据自身的 ProviderSet 条目
  - 编译产物：跑 `wire` 更新 `cmd/wire_gen.go`
- 不写 `conf.proto` / `config.yaml`；`Data.Database` 与 `data.database` 由 postgres 组件负责。

**interface 输入与输出**

- 输入：`<app>`、`--downstream <app>.<RpcService>...`；需要已安装 `grpc-client`。
- 输出，按下游 RPC 服务：
  - `biz/repo.go`：视图结构体 + 下游 Repo 接口
  - 视图字段类型：标量直传；`google.protobuf.Timestamp` → `*time.Time`；enum → `string`；其他 message → `any`（复杂字段手写补齐），保证骨架可编译
  - `internal/data/<service>.go`：按 RPC service 命名的适配器（`StoreService` → `store.go`），独占 `v1.<Service>Client` 与 `*grpc.ClientConn`；方法实现、`toBiz` 转换；无注解/复杂 RPC 的 TODO 骨架签名与 Repo 接口一致。两个下游应用有同名 service 时升级为 `<downstream>_<service>.go`，类型/字段/构造器用 `<downstream><Service>` 前缀。
  - `internal/data/data.go`：每个适配器一个强类型字段（`store *storeRepo`）、`data-init` 初始化、`data-close` 关闭、ProviderSet 条目；不使用 `map[string]*grpc.ClientConn`。
  - `internal/conf/conf_grpc_client.proto`：每个下游应用追加强类型 message（`fulfillment` → `message Fulfillment`）与 `Clients` 字段（字段号取当前最大号 +1）；`Clients` 壳由 `grpc-client` 组件作为 `Bootstrap` 字段 3 添加。`Clients` 按下游应用分组（endpoint 是应用级），`Data` 字段与适配器按 RPC service 命名
  - `configs/config.yaml`：对应 endpoint；首次生成时把组件的 `clients: {}` 展开为块
  - 跑 `buf generate --path` 与 `wire`
- interface 应用不生成表 CRUD。

### 3.8 `gen proto`

- 输入：`<app>`；`--all` 或 `--repo <Name>...`；只适用于 service / admin 应用。
- `--all`：为 `biz/repo.go` 中没有对应 proto service 的 Repo 生成标准 CRUD proto。
- `--repo`：只处理指定 Repo 接口名（如 `StoreRepo`）；名字不存在报错；该 Repo 没有实体结构体时报错。
- 存在性按 proto service 判定，不看文件名：扫描 `api/<app>/v1/*.proto`，已有对应 service（实体 `Store` → `StoreService`）即视为已存在。
- 生成策略 create-only：已有 proto 永不改写；目标文件已存在但没有声明对应 service 时报错，不覆盖。
- 输出：`api/<app>/v1/<entity>.proto`；实体 message、五条 CRUD rpc（`Create / Get / List / Update / Delete`），每条带 `// repo:` 注解。
- 不跑 buf / wire / build：只写源码。`*.pb.go` 由 `gen api` 的 buf 步骤生成。
- `--check` 验证 repo.go 的每个 Repo 都有对应 proto service，不检查 `*.pb.go` 新鲜度；interface app 的 `--check` 视为通过，普通执行报错并说明 proto 手写。
- interface app 的本地 proto 手写，不生成 CRUD proto。

### 3.9 `gen api`

- 输入：`<app>`；`--all` 或 `--proto <path>...`。
- proto 契约是输入：`--all` 处理 `api/<app>/v1/*.proto` 的全部 service；`--proto` 只处理指定文件。
- service / admin 应用上没有 proto 文件时报错，并提示先运行 `gen proto <app> --all`。
- 对每个 RPC：
  - **有注解** `// repo: StoreRepo.FindByID`：
    - 校验 `biz/repo.go` 中存在该接口与方法；不存在直接报错。
    - 生成 `service/<service>.go` 的转换与调用。
    - 生成 `biz/<service>.go` 的 usecase 方法，方法体调用对应 Repo 方法。
    - 链路到 Repo 接口为止；`internal/data/<table>.go` 的实现归 data 模块。
  - **无注解**：按复杂业务处理，生成可编译的 TODO 骨架，不生成 Repo 调用。
- 批量更新 `biz/biz.go`、`service/service.go`、`server` 注册；按 service/method 排序。`server` 构造器的 service 参数插在 `// kratos-kit:server-params` 之前（组件安装的中间件参数留在标记之后），无标记的旧骨架保持原行为。
- 只补缺失方法，不覆盖已有方法体。
- 运行 `buf` / `wire` / `tidy` / `build`，并更新编译产物；失败回滚。
- api 不写 `data/`，也不写 conf/config；只读 `biz/repo.go` 的接口。

## 4. 组件

### 4.1 组件目录与清单

组件目录内嵌在 kratos-kit，项目不携带、不覆盖。每个组件一个目录：

```text
components/postgres/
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
- `modules`：Go 模块 path、default、min，以及可选的 `tools` 列表（该 module 内要加入 `go.mod` `tool` 指令的工具包路径，必须位于 module path 内）；库和工具共用该 module 的版本。
- `tools`：非 Go 工具名、`manager = "mise"`、带 backend 的 `spec`（如 `aqua:koalaman/shellcheck`）、default、min；禁止裸名 spec。
- `files`：`src → dst`；`dst` 相对 app 目录，kit 校验不得逃逸。
- `proto_files`：组件自有 `conf_<component>.proto`；组件只提供 message 体，kit 生成文件头。
- `proto_fields`：插入 `Data` / `Bootstrap` 的字段名、类型、固定字段号。
- `seams`：目标文件、标记名、插入模板；可选 `layers` 限定只在某些层安装（空表示组件允许的所有层，必须是组件 `layers` 的子集）。

### 4.2 装配缝与配置 proto

- 共享 `conf.proto` 保留 `Bootstrap`、`Server` 与 `// kratos-kit:conf-messages` 插入点；`import` 块带 `// kratos-kit:conf-imports` 标记，`Bootstrap` 带 `// kratos-kit:bootstrap-data` 标记。`Data` 消息由首个数据组件安装时创建，带 `// kratos-kit:conf-fields` 标记；骨架期不存在。
- 每个组件配置 message 放在 `internal/conf/conf_<component>.proto`；kit 生成 `syntax` / `package` / `go_package` / imports 文件头。
- kit 在共享文件加 import 与字段行；`Bootstrap` 的字段号 1、2 保留给 `server`、`data`，组件与 `clients` 字段从 3 起；同一消息内字段号不得重复。
- 其他装配缝：`internal/data/data.go` 的 providers / data-fields / data-params / data-init / data-close；`configs/config.yaml` 的 config-data；`internal/conf/helpers.go` 的 conf-helpers（组件派生方法追加到单文件，不新建 `*_helper.go`）；`internal/conf/conf_grpc_client.proto` 的 clients-fields；`internal/conf/conf.proto` 的 bootstrap-data（共享 Data 字段）、bootstrap-fields（组件自己的 `Bootstrap` 字段）与 conf-messages（共享消息创建）；`internal/data/data.go` 的 data-downstreams（`Data` 内的下游适配器字段）；`cmd/wire.go` / `cmd/main.go` 的 wire 参数与组合根；service / admin `cmd/main.go` 的 `app-params`（`newApp` 参数列表）与 `app-servers`（`kratos.Server(...)` 调用），供 MQ 等需要进程生命周期的组件传输挂入；`server/grpc.go` / `http.go` 的 `server-params`（构造器参数）、`middleware-tracing` / `middleware-logging` / `middleware-auth`（中间件槽位），以及 `server/server.go` 的 `server-providers`（ProviderSet 条目）。
- seam 可声明 `layers`，安装与 `app list --check` 都只处理当前 app 层适用的 seam；service / admin 与 interface 的 server 文件不同，组件为每个目标各声明一条 seam，`grpc.go` 的 seam 层为 `service` / `admin`，`http.go` 的 seam 层为 `interface`。
- 所有装配缝都是追加式的：标记位于它扩展的构造内部，片段行插在标记之后；三个 `middleware-*` 槽位在骨架中固定顺序，组件只往自己的槽位追加，因此链顺序不依赖安装先后。`config-data` 在根键缺失时创建根键（`config-data-root` 指令选择 `data` / `clients` / `auth` / `tracing` 等根）并在根内放标记。片段已应用（每个非指令、非空行都已出现）时跳过，因此多组件可叠加在同一文件、重跑幂等。`app list --check` 会渲染片段并与目标内容比较，删掉中间件/字段行会报漂移，而不只是检查标记是否存在。
- 标记之外的内容不由组件修改；失败或删除组件时撤销叶子文件、import、字段与装配项。

### 4.3 外部组件

v1 不启用外部组件安装：不暴露 `--from`，只读内置组件目录。`component.toml` 的 `schema`、`source` / `ref` / `commit` 元数据字段、seam 协议先定好，启用时是增量。

未来启用门槛（全部满足）：

1. 受信来源：allowlist，或签名 commit/tag + 钉死 commit。
2. 安装到 staging，强制 diff 审查，显式 `--apply` 才写项目。
3. 禁止 hooks 与外部生成器；只允许清单、模板、依赖与装配缝声明。
4. 路径逃逸校验：只允许 app 目录、`deploy/docker/<app>.Dockerfile`、`deploy/compose/services/<app>.yml` 与声明的 modules/tools 结构化修改。

沙箱/签名只解决来源与安装进程隔离，不能证明生成的 Go 代码安全；真正的闸门是 allowlist + diff 审查 + 代码 review。

## 5. 文件归属

| 模块 | 拥有的文件 | 批量命令 |
| --- | --- | --- |
| app new | 核心骨架、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile`、项目 `go.mod` 的骨架运行库基线 `require` 条目、元数据 app 条目、初始编译产物 | `app new` |
| layout | `go.mod` / `go.sum` 的 toolchain 与 `tool` 指令基线（Go 版本、`tool` 指令及工具 module 版本），`mise.toml` 工程级工具 | `project new`（复制） |
| 组件 | `internal/data/<component>.go`、`internal/server/<component>.go`、`internal/observability/<component>.go`、`internal/conf/conf_<component>.proto`（含 `conf_grpc_client.proto` 的 Clients 壳）、`conf.proto` 的 import/字段（含按需创建的 `Data` 消息、`Clients` / `Auth` / `Tracing` 字段）、`config.yaml` 的 data / clients / auth / tracing 段、`internal/data/data.go` / `wire.go` / `main.go` / server 装配缝（`server-params`、`server-providers`、`middleware-*`；MQ 另有 `app-params` / `app-servers` 与只写一次的 `internal/data/rocketmq_handlers.go` 用户桩）、组件声明的 `go.mod` / `mise.toml` 条目 | `app component add` |
| data | `biz/repo.go`、`internal/data/<table>.go`、`internal/data/queries/*.sql`、`internal/data/data.go` 的 ProviderSet 条目、下游 `internal/data/<service>.go` 与 `Data` 的强类型字段、`Clients` 下游 message/字段与 endpoint | `gen data` |
| api 契约 | `api/<app>/v1/*.proto` | `gen proto` |
| api 链路 | `biz/<service>.go`、`service/<service>.go`、`server/*`、`biz/biz.go`、`service/service.go` | `gen api` |

- 文件级归属，不是目录级：`internal/data/data.go` 的骨架归 app new，组件与 data 只改自己的装配项；`internal/data/<resource>.go` 归组件或 data。
- `go.mod` / `go.sum` 的 toolchain 与 `tool` 指令归 layout（随 `project new` 复制）；应用骨架运行库基线 `require` 归 `app new`（缺失才写、已有条目保留）；组件只追加自己声明且缺失的 `require` / `tool` 条目。传递依赖与 direct / indirect 标注由 `go mod tidy` 派生，不算归属；`grpc` 由基线固定（layout 工具依赖与 `app new` 基线一致，高于 `grpc-client` 的 min），组件不覆盖已有版本。
- `internal/server/*.go` 的骨架归 app new；组件只在 `server-params` / `server-providers` / `middleware-*` 标记处追加，`gen api` 只加 service 注册与构造器参数（参数插在 `server-params` 之前）。
- api 契约与 api 链路都只读 `biz/repo.go` 的接口与结构体；`gen proto` 写 proto，`gen api` 不写 proto；两者都不写 conf/config，不写 `data/`。
- data 不写 api 文件；组件已安装 conf/config 的 schema，表模式不再改。下游模式由 gen data 追加 `Clients` 下游 message/字段、endpoint 与强类型 `Data` 字段；`Data` 不使用连接 map。
- 编译产物不再固定归 `app new`：`gen api` / `app component add` / `gen data` 下游负责跑 buf / wire、更新 `conf.pb.go` / `*.pb.go` / `wire_gen.go`，并纳入回滚。`gen proto` 只写 proto 源码，不跑工具；`*.pb.go` 由随后的 `gen api` 生成。
- `biz/repo.go` 每服务一个：`app/<layer>/<svc>/internal/biz/repo.go`；放领域结构体 + Repo 接口。不是 DTO；DTO 转换在 `service`。

## 6. 注解

- 形式：proto RPC 注释

  ```proto
  // repo: StoreRepo.FindByID
  rpc GetStore(GetStoreRequest) returns (GetStoreResponse);
  ```

- 与现有 `// perm:` 注释风格一致。
- 生成器读取注解；接口或方法不存在时直接报错。
- 无注解端点按复杂业务处理，只生成 TODO 骨架。

## 7. 批量与幂等

- data、proto 与 api 都能批量执行：按表、按 Repo、按 proto service；输出按表名、Repo 名、service 名、方法名排序。
- 只补缺失文件与方法；已有实现不覆盖。
- `biz/repo.go` 采用追加式生成：只追加缺失的结构体、接口、方法；手写类型可直接写在 `repo.go`，不建 `repo_custom.go`。schema 变更只报告差异，不自动改已有声明。
- service / admin 应用：`app component add postgres sqlc` → `gen data` → `gen proto` → `gen api`；data 先跑，契约其次，链路最后；data 单独可编译，proto 只写源码。
- interface 应用：`app component add grpc-client` → `gen data --downstream`；`Clients` 壳与 endpoint 同源，适配器按 RPC service 命名并各自独占连接，data 单独可编译。
- `app component add` 的四种安装状态见 3.6；重复执行不产生重复文件、字段或 ProviderSet 条目。
- 元数据只在命令成功结束后写入；失败不得留下半登记的 app 或组件。

## 8. 测试

- 单元：名称校验、注解解析、文件归属、追加式 AST、主键/类型映射、Compose 片段、命令解析；元数据读写与规范化、组件清单校验、工具声明与多组件合并、装配缝插入、proto 文件头/import/字段号合并、安装状态、版本策略、路径逃逸、`app list --check` 漂移、Dockerfile 渲染；`Data` 消息按需创建（骨架无 Data，首个数据组件创建，后续组件幂等）；下游适配器按 RPC service 命名、同名升级、`Data` 无连接 map；MQ 组件：`Envelope` 编解码（protobuf 与 JSON，payload 在 JSON 中均为 base64）、订阅校验与按 group 聚合、消费者 `Start` 失败传播、生产者惰性构造/启动与失败重试、`app-params` / `app-servers` 装配缝插入与订阅桩不覆盖。
- golden：`project new` 项目骨架（内建 layout 默认、外部 layout 覆盖、排除、改写、`tools/kratos-kit/templates/**` 不复制、layout 元数据不复制、`kratos-kit.toml`）；`app new` service/admin/interface 核心树（含 Dockerfile、Compose、最小 `data.go`、conf 标记；admin 复用 service 模板，仅路径与层名不同）；`project init`；`app component add` v1 组件（含 logging / tracing / auth 的层过滤与中间件顺序）；`app list` 表格与 JSON；`gen data`（fixture `models.go` + 约定）；`gen proto`（标准 CRUD proto、按 service 判定存在性、create-only）；`gen api`（有/无注解、keyset、update_mask）。
- 内建 layout 快照与 `layout/` 一致性测试：快照过期时提示运行 `go generate ./internal/layout`。
- 集成：生成到临时目录，`go build ./...`（或 `go vet`），二次执行幂等，`--check` 通过/漂移失败，`--dry-run` 不写；模拟 buf/wire 失败验证回滚；验证 stale `conf.pb.go` 能被 `--check` 发现。
- `app new` 后在生成项目里执行 `go build ./...`；`make gen && make build` 作为 layout 侧验收。
- sqlc 依赖：单元测试用 fixture `models.go`；需要 sqlc 的集成测试在 sqlc 缺失时跳过。
- 本仓库用 `go build ./...` / `go test ./...`；不接 CI。

## 9. 验收场景

1. `project new` 缺省使用内建 layout、显式 `--layout` 使用外部 layout，生成项目骨架：`api/`、`app/`、`deploy/compose/services/` 为空；`tools/kratos-kit/templates/` 不存在；layout 自带的 `kratos-kit.toml` 不复制；写出的元数据含 project 与 layout（内建为 `layout = "builtin"`，无 ref/commit）。
2. `app new <name> --service` / `--admin` / `--interface` 生成核心骨架、conf/config、Compose 片段、Dockerfile、最小 `data.go`、本单元编译产物与元数据条目；`admin` 除目录 `app/admin/<name>` 与元数据 `layer = "admin"` 外与 service 一致（同 gRPC 端口、同文件集合与内容路径替换）；`conf.proto` 不含 Data 消息或 Data 字段；在生成项目里 `go build ./...` 通过。
3. `project init` 在已有 layout 项目写出元数据；`app list` 能列出应用；`app list --check` 在目录缺失或组件缺文件时非零退出。
4. `app component add <app> postgres sqlc`：自动带 postgres；生成 `conf_postgres.proto`、`internal/data/postgres.go`、`Data.Database`、`data.database`、`sqlc.yaml`、单文件 goose 迁移 `migrations/00001_init.sql`、`internal/data/queries/`；`go.mod` 增加 sqlc 与 goose 的 `require` 以及两条 `tool` 指令，不写 `mise.toml`；`go build ./...` 通过；重复执行幂等；元数据记录组件。
5. 组件层限制：interface 加 postgres、service 加 grpc-client 报错；`sqlc` 自动解析 `postgres`；循环依赖报错。
6. `gen data <app> --all`：不修改 conf/config；生成 `biz/repo.go`、`internal/data/<table>.go`、queries、ProviderSet 条目；跑 wire 后可编译。
7. `gen proto <app> --all`：为缺失的 Repo 生成标准 CRUD proto；只写源码，不跑 buf，不产生 `*.pb.go`；已有对应 proto service 的 Repo 跳过；重复执行幂等。
8. `gen api <app> --all`：处理全部 proto；跑 buf + wire；有注解生成 service → usecase → Repo 链路，无注解出 TODO 骨架；没有 proto 时提示先跑 `gen proto`。
9. `app component add <app> grpc-client` 后 `gen data <app> --downstream fulfillment.StoreService`：安装完壳即可启动（`clients: {}`）；生成 `Clients` 强类型字段、endpoint、`Data.store` 与 `store.go`，适配器独占连接；同名 service 升级为 `<downstream>_<service>.go`；data 单独可编译。
10. `app list --check` 不把 port/image 与 conf/compose 的值差异当漂移；只在登记表与文件系统结构不一致时失败。
11. 安装失败（模拟 buf / wire / go build 失败）回滚文件与元数据；`--dry-run` 不写；`--check` 不写且能发现漂移。
12. 版本策略：`go.mod` / `mise.toml` 已有版本保持不变；缺失时写入默认版本（Go 工具写 `require` + `tool`，非 Go 工具写带 backend 的 mise spec）；低于最小版本时报错。
13. v1 不暴露外部组件 `--from`；`component.toml` 的 `source` / `ref` / `commit` 字段保留但只写 `embedded`。
14. 同名应用跨层或任一输出根已存在时 `app new` 失败；service / admin 传 `--http-port`、interface 传 `--grpc-port` 报错；`--service` / `--admin` / `--interface` 多选或全不选报错。
15. `app component add <app> rocketmq`（service / admin）：自动通过 `Data` 字段 3 创建/追加 `RocketMQ` 配置（`data.rocketmq`，endpoint/access_key/access_secret 必填），安装 `internal/data/rocketmq.go` 与只写一次的 `internal/data/rocketmq_handlers.go` 桩，经 `app-params` / `app-servers` 把消费者挂进 `newApp`；interface 加 `rocketmq` 报错；缺少 `data.rocketmq` 或空凭据时 `Bootstrap.Validate()` 启动失败；重复执行幂等且不覆盖已编辑的订阅桩。
</content>
