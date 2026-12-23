# app 命令：`app new` 与 `app list`

## `app new`

### 输入

- `<name>`、`--service` / `--admin` / `--interface` 三选一、端口参数、`--image-prefix`（默认 module 最后一段）。
- service 与 admin 用 `--grpc-port`（默认 9000），interface 用 `--http-port`（默认 8080）；传入与所选层无关的端口标志报错。
- `--admin` 复用 `service` 模板与全部生成行为（端口、conf/server/data、Dockerfile、Compose、gRPC 健康检查、组件与 gen 流程都与 service 相同），仅输出目录为 `app/admin/<name>`、元数据 `layer = "admin"`；除 `app/admin` 路径与层名外，生成内容与 service 一致。
- 项目根为从 cwd 向上最近的 `go.mod` 目录；`Module` 从它读；`EnvPrefix` 由 `<name>` 派生（大写，`-` → `_`）。
- 应用名全局唯一；目标 `app/<layer>/<name>`、`api/<name>`、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile` 任一存在即失败。
- 目标项目必须已有 `kratos-kit.toml`；元数据缺失时报错并提示先执行 `project init`。
- 不接受组件参数；组件通过 `app component add` 安装。

### 输出

一个应用单元的核心骨架（admin 输出到 `app/admin/<name>`，其余同 service；下文 `app/<layer>/<name>` 对三层通用）：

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

写入前先运行工具预检（`buf` 与 `wire` 可用）；随后向项目 `go.mod` 补写缺失的应用骨架运行库基线 `require`（已有条目原样保留），再按 conf → api → `go mod tidy` → wire 顺序生成编译产物。失败时回滚本次创建的文件与 `go.mod` / `go.sum` / 元数据变更。

**不生成**：`Data` / `Database` 配置字段、pgx 数据层、`migrations/`、`sqlc.yaml`、`internal/data/queries/`。这些由 `app component add` 安装。

### `conf.proto`

- `Bootstrap { Server server = 1; }`；`Server` 按层是扁平 `ServerGRPC` / `ServerHTTP`。`app new` 不写 `Data` 消息、`Data data = 2` 或 `Clients`。
- 共享文件带 `// kratos-kit:conf-imports`、`// kratos-kit:bootstrap-data`、`// kratos-kit:bootstrap-fields`、`// kratos-kit:conf-messages` 标记；各层都有 `bootstrap-fields`，组件（如 auth / tracing / grpc-client）可追加自己的 `Bootstrap` 字段；`conf-messages` 是共享消息的插入点，骨架期没有 Data 类型。
- 首个声明 `Data` 字段的数据组件（postgres / redis / rocketmq）安装时，kit 在 `conf-messages` 处创建 `message Data { // kratos-kit:conf-fields }`，在 `bootstrap-data` 处写入 `Data data = 2 [(buf.validate.field).required = true]`，随后写入该组件的字段与 `config.yaml` 的 `data:` 段；后续数据组件只追加字段。interface 的 `Clients` 由 `grpc-client` 组件作为 `Bootstrap` 字段 3 添加，config 仍是根级 `clients:`。
- 消息形状与 `app new` 骨架模板一致（`Data` 字段与配置段由组件补齐）；`Bootstrap.Validate()` 用 protovalidate；CEL 规则由组件安装时添加。
- 配置段与字段同源：没有数据组件时 `Bootstrap` 不引用 `Data`，`config.yaml` 也没有 `data:`；首个数据组件同时创建消息、字段与 `data:` 段。启动参数校验全部由 `Bootstrap.Validate()` 的 protovalidate 规则完成：`Data data = 2` 与组件消息字段标 `required = true`，字段值用 proto 规则；缺少 `data:` 段时启动即报校验错误。生成代码（`data-init` 片段、组件的构造函数、下游适配器）不手写 nil / 空值校验，直接使用校验后的配置。

### 其余骨架文件

- `configs/config.yaml`：只含 `server`；不含 `data`。数据配置由组件安装。
- `internal/conf/helpers.go`：只提供层的 timeout 方法（service / admin `ServerGRPC.GRPCTimeout()`，interface `ServerHTTP.HTTPTimeout()`）；`Database.ConnLifetime()` 由 postgres 组件在 `// kratos-kit:conf-helpers` 标记处追加到同一文件，helper 不按组件拆文件；追加的导出方法前保留空行，避免标记注释并入方法文档注释而触发 lint。
- `internal/server`：从 conf getter 取传输配置，调用层 timeout 方法，错误直接 `panic`；中间件链固定为 `recovery.Recovery()` → `middleware-tracing` 槽位 → `middleware-logging` 槽位 → `middleware-auth` 槽位 → `validationMiddleware()`，`validationMiddleware()` 定义在模板生成的 `internal/server/validation.go`。构造器是多行签名，参数列表末尾带 `// kratos-kit:server-params`，`server.go` 的 `ProviderSet` 带 `// kratos-kit:server-providers`；骨架本身不做 nil 兜底分支。interface 的 `/healthz` 用 `srv.HandleFunc` 返回 200。
- `internal/data/data.go`：最小、与组件无关的装配缝：`Data` 结构体、`NewData`、`Close`、`ProviderSet`；带 `// kratos-kit:data-fields`、`// kratos-kit:data-params`、`// kratos-kit:providers` 等标记；不含 pgx、conf.Data、下游连接。
- `cmd/wire.go`：`wireApp(*conf.Server, *slog.Logger)`，包含 `server.ProviderSet`、`data.ProviderSet`、`biz.ProviderSet`、`service.ProviderSet`；不传 `*conf.Data`。组件安装时通过标记追加参数。
- `cmd/main.go`（service / admin）：`newApp` 参数列表带 `// kratos-kit:app-params` 标记、`kratos.Server(...)` 调用内带 `// kratos-kit:app-servers` 标记，供 MQ 等需要进程生命周期的组件把 `transport.Server` 挂入 `kratos.App`；标记之外保持骨架形态。
- 占位契约：`service <PascalName>` + `rpc Ping(PingRequest) returns (PingResponse)`；`PingRequest` / `PingResponse` 各含 `string msg`，service 回显 `msg`；interface 的 RPC 带 `google.api.http GET /v1/<name>/ping`，service / admin 不带；生成 `proto → server → service → biz` 的最小链路。Go 侧为 `<PascalName>Service` / `<PascalName>Usecase`，文件为 `internal/service/<name>.go` / `internal/biz/<name>.go`；service 层嵌入生成的 `Unimplemented<PascalName>Server`，biz 不嵌入。
- 错误契约：生成纯枚举文件 `api/<name>/v1/error_reason.proto`（`enum ErrorReason`，含 `<ENV_PREFIX>_UNSPECIFIED = 0`），只登记客户端会按 reason 分支的业务拒绝；注释按层说明领域服务与接入层（BFF）的错误归属及错误守卫用法，值只增不改名、编号不复用。
- `Makefile`：`include ../../../Makefile.svc`。

### 部署与编译产物

- Dockerfile：`deploy/docker/<name>.Dockerfile`，多阶段；构建阶段用 `golang:<go.mod 的 go 指令主次版本>`，`CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/<name> ./app/<layer>/<name>/cmd`；运行阶段 `alpine:3.20` + `ca-certificates`，service / admin 放 `grpc-health-probe` 及其下载依赖，interface 装 `curl`；非 root；`EXPOSE` 端口。
- Compose 片段：镜像 `<image-prefix>/<name>:dev`，service / admin 用 `<grpc-port>`，interface 用 `<http-port>`，`restart: unless-stopped`，healthcheck 与现有 layout 一致；增加 `build: { context: ../../.., dockerfile: deploy/docker/<name>.Dockerfile }`。
- 编译产物用项目级 `buf.gen.config.yaml` / `buf.gen.yaml` 加 `--path` 生成，不引入 app 专用 buf 模板；`app new` 不更新 buf 配置。interface 的 TS/OpenAPI 由 `client-contract` 组件安装的客户端契约模板与生成钩子按 `app/interface/*` 生成；`app new` 不安装该组件。

### 执行与输出

- 模板先渲染到内存并 gofmt，成功后才写盘；写入前完成 `buf` / `wire` 预检；任一步失败都回滚本次创建的文件/目录以及 `go.mod` / `go.sum` 改动。
- 成功后打印 App、Layer、Path、Image、Port、生成物与 Next steps（`make build` / `make run`）；不提示手工维护 `types`。
- 不自动执行 `make gen`。
- 不修改 `docs/`（不写、不重新渲染、不校验）、`buf.*.yaml` 或生成项目的其他全局配置；结构性变更完成后，由后续 `app list --check` 验证登记。文档刷新只能通过显式 `kratos-kit docs render`（见 [docs-render.md](docs-render.md)）。

## `app list`

- 输出表格：`NAME`、`LAYER`、`PORT`、`COMPONENTS`、`PATH`。
- `--json`：数组，元素含 `name`、`layer`、`port`、`image`、`components`（`{name, source}`）、`path`。
- `--check`：只读，检查登记表 ↔ 文件系统的结构一致性，任一漂移非零退出：
  - 元数据里的 app 目录不存在；
  - 目录存在但元数据没有登记；
  - 元数据里的组件缺 manifest 声明的文件、装配缝片段未应用，或项目级贡献（`deploy/compose/dev/`、`script/gen.d/`、`script/setup.d/`、`gen.files`）缺失；
  - 元数据引用了组件目录里已不存在的组件；
  - 目录里存在组件的特征文件但元数据没有登记该组件：只报告漂移并提示 `app component add <app> <component> --adopt`，不自动登记。
- 不比较 `port` / `image` 与 `config.yaml` / Compose 片段里的值。
- v1 项目兼容：`conf.proto` 没有任何 `kratos-kit:` 标记的应用视为 v1 项目（`--adopt` 登记），`--check` 不检查其组件文件与装配缝，只检查 app 目录与组件名是否仍存在。
- 范围不变：`--check` 只检查元数据与结构/组件文件，不检查也不修改文档；消费者自定义 `docs/**`（如数据模型 spec）不影响本命令。ADR 格式检查是独立、显式、opt-in 的 `kratos-kit docs check --adr`，与 `app list --check` 无关联。

### `app list --check --json`

- `app list --check --json` 输出稳定 JSON 对象：无漂移时 `{"ok":true,"root":"<项目根绝对路径>","drifts":[]}`；有漂移时 `ok:false`、`drifts:[{"app":"<应用名，可省略>","message":"..."}]` 与 `error:{"code":"registry_drift","message":"N registry drift(s)","details":[{"code":"registry_drift","message":"..."}]}`，并以非零退出；人类模式（不带 `--json`）行为不变，仍把状态与漂移写 stderr。无 `--check` 时 `--json` 仍输出应用数组。
