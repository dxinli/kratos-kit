# kratos-kit 代码生成工具需求

## 1. 目标

在本仓库实现 `kratos-kit`，模块 `github.com/dxinli/kratos-kit`，使用 `cobra` + `pflag`。

提供两类能力：

- 新项目 / 新应用骨架：`new`、`app new`。
- 数据层与 API 层代码生成：`gen data`、`gen api`。

生成器只处理可推导的简单 CRUD；复杂业务（join、聚合、多下游组合）生成可编译骨架，业务逻辑手写。

## 2. 非目标

- 不生成复杂业务逻辑。
- ADR 只记录布局/架构决策；术语变更只改 `GLOSSARY.md`。
- 本阶段不接入 CI 门禁。
- `app new` 不执行项目级 `make gen`，只生成自己单元的编译产物。
- 不内嵌项目骨架模板；项目骨架来自外部 `--layout`。
- 应用骨架模板内嵌在 kratos-kit；layout 不携带应用模板。

## 3. 命令与输入输出

### 3.0 命令语法

```text
kratos-kit new <dir> --layout <path|url> [--ref <ref>] --module <path> [--name <project>] [--env-prefix <PREFIX>]
kratos-kit app new <name> --service|--interface [--grpc-port 9000|--http-port 8080] [--image-prefix <prefix>]

kratos-kit gen data <app> \
  (--all | --table <t>... | --downstream <app>.<RpcService>...) \
  [--dry-run|--check]

kratos-kit gen api <app> \
  (--all | --proto <path>...) \
  [--dry-run|--check]
```

- `gen data` / `gen api` 是子命令；`gen --service/--server/--biz/--data` 层开关注销。
- `<app>` 必填且全局唯一；按 `app/service/<app>` / `app/interface/<app>` 定位，命中两个时报错；不接受 `--layer`。
- `app new <name>` 的 `<name>` 全局唯一；目标 `app/<layer>/<name>`、`api/<name>`、`deploy/compose/services/<name>.yml` 任一存在即失败。
- `app new` 的 `--service` / `--interface` 二选一且必填；同时给出或都不给报错。
- `--table` / `--downstream` / `--proto` 用 `StringSlice`：可重复、可逗号分隔。
- `--all` 与显式列表互斥；interface 的 data 没有 `--all`，必须给 `--downstream`。
- `--dry-run` 只打印计划；`--check` 不写，漂移时非零退出。二者互斥。
- `gen data` / `gen api` 的 `Long` 与 `Example` 必须说明生成的是数据层 / API 层，并给出 `--all`、`--table` / `--downstream`、`--proto` 示例。

### 3.1 `new`

- 输入：`--layout`（必填；本地路径或 git URL + `--ref`）、`--module`（必填）、`--name`（默认目标目录名）、`--env-prefix`（默认 name 大写）。
- 输出：复制 layout 模板仓库的 tracked 文件，并改写模块路径、项目名、环境前缀。
- 排除：
  - `.git`、`_output`、`.tmp`
  - `app/**`、`api/**`（生成空目录）
  - `deploy/compose/services/**`（生成空目录）
  - `tools/kratos-kit/templates/**`
  - `*.pb.go`、`clients/packages/types/src/gen/**`、`docs/openapi/openapi.yaml`
- 目标目录必须为空（或只含 `.git`）；不自动 `git init`；不自动执行 `make setup` / `make gen`。
- 应用骨架模板内嵌在 kratos-kit；layout 不携带应用模板，`new` 排除 `tools/kratos-kit/templates/**`。
- 项目骨架：`api/`、`app/`、`deploy/compose/services/` 为空；应用单元与 Compose 片段由 `app new` 生成。
- v1 不提供默认模板地址。

### 3.2 `app new`

- 输入：`<name>`、`--service` 或 `--interface`、端口参数、`--image-prefix`（默认 module 最后一段）。
  - service 只用 `--grpc-port`（默认 9000），interface 只用 `--http-port`（默认 8080）；显式传入无关标志报错。
  - 项目根为从 cwd 向上最近的 `go.mod` 目录；`Module` 从它读；`EnvPrefix` 由 `<name>` 派生（大写，`-` → `_`）。
- 输出：一个应用单元骨架：
  - `Makefile`
  - `cmd/main.go`、`cmd/wire.go`
  - `configs/config.yaml`
  - `internal/conf/`（`conf.proto`、`doc.go`、`validate.go`、`helpers.go`）
  - `internal/server/`
  - `internal/service/`
  - `internal/biz/`
  - `internal/data/`
  - `api/<name>/v1/<name>.proto`
  - `deploy/compose/services/<name>.yml`
- `conf/config`：service 只含 `Server.grpc` + `Data.database`；interface 只含 `Server.http`；字段用 `address`，timeout 用字符串；不含 Redis。
- `conf.proto` 的消息形状与 layout 参考应用（`app/service/fulfillment`、`app/interface/staff`）一致：`Server` 下用扁平消息 `ServerGRPC` / `ServerHTTP`，`Data` 下用扁平消息 `Database`；`Database` 带 `driver`、`source`、`max_open_conns`、`max_idle_conns`、`conn_max_lifetime` 与 message 级 CEL（`max_idle_conns <= max_open_conns`）。
- `conf.Bootstrap` 提供 `Validate() error` 方法，运行时用 `protovalidate.Validate` 执行 `buf.validate` 规则；`cmd/main.go` 在 `Scan` 后调用 `bc.Validate()`。`helpers.go` 按层提供 `ServerGRPC.GRPCTimeout()` / `ServerHTTP.HTTPTimeout()`（以及 service 的 `Database.ConnLifetime()`），不导出包级时长解析函数。
- `internal/server` 与参考应用一致：从 `conf.Server` 的 getter 取传输配置，调用层的 timeout 方法，错误直接 `panic`；中间件含 `recovery.Recovery()` 与 `pkg/validation.Middleware()`；不做 nil 兜底分支。interface 的 `/healthz` 用 `srv.HandleFunc` 返回 200。
- 占位契约：`service <PascalName>` + `rpc Ping(PingRequest) returns (PingResponse)`；`PingRequest` / `PingResponse` 各含 `string msg`，service 回显 `msg`；interface 的 RPC 带 `google.api.http GET /v1/<name>/ping`，service 不带；生成 `proto → server → service → biz` 的最小链路；service 命名为应用名（如 `Staff`、`Fulfillment`），Go 侧为 `<PascalName>Service` / `<PascalName>Usecase`，文件为 `internal/service/<name>.go` / `internal/biz/<name>.go`，两层都嵌入生成的 `Unimplemented<PascalName>Server`。
- `Makefile` 与参考应用一致：`include ../../../Makefile.svc`。
- 同时生成本单元的编译产物：`internal/conf/conf.pb.go`、`api/<name>/v1/*.pb.go`、`cmd/wire_gen.go`。使用项目级 `buf.gen.config.yaml` / `buf.gen.yaml` 加 `--path` 生成，不引入 app 专用 buf 模板；不跑 sqlc，不跑项目级 `make gen`。
- `app new --service` 另生成空 `migrations/`；`sqlc.yaml` 与 `internal/data/queries/` 由 `gen data` 第一次建表时生成。
- `app new` 不更新 `buf.gen.yaml` / `buf.gen.config.yaml`；interface 的 TS/OpenAPI 由 layout 的 `buf.gen.client.yaml` 按 `app/interface/*` 生成。
- 模板先渲染到内存并 gofmt，成功后才写盘；`buf` / `wire` 预检；生成失败删除本次创建的文件/目录。
- 应用名全局唯一；目标任一输出根已存在即失败。
- 成功后打印 App、Layer、Path、Image、Port、生成物与 Next steps（`make build` / `make run`）；不提示手工维护 `types`。
- 不自动执行 `make gen`。

Compose 片段：

- service：镜像 `<image-prefix>/<name>:dev`，端口 `<grpc-port>`，`restart: unless-stopped`，healthcheck 用 `["CMD", "grpc_health_probe", "-addr=127.0.0.1:<grpc-port>"]`。
- interface：镜像 `<image-prefix>/<name>:dev`，端口 `<http-port>`，`restart: unless-stopped`，healthcheck 用 `["CMD", "curl", "-fsS", "http://127.0.0.1:<http-port>/healthz"]`。
- 只写片段，不改根 compose。

### 3.3 `gen data`

data 模块写数据侧文件与数据相关的 conf/config；server 配置由 `app new` 骨架提供。

**schema 读取（service 应用）**

- 用 sqlc 读 `migrations/*.sql`：工具生成临时 `sqlc.yaml`，`schema` 指向 migrations，`queries` 放一个 dummy `SELECT 1`，开 `emit_pointers_for_null_types`，运行 `sqlc generate`。首次建表时另写持久 `sqlc.yaml`。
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

**service 输入与输出**

- 输入：`<app>`；`--all` 或 `--table <t>...`。
- 输出，按表：
  - `biz/repo.go`：领域结构体 + Repo 接口
  - `data/<table>.go`：完整 CRUD 实现
  - `data/queries/<table>.sql`：sqlc 查询
  - `data/data.go`：数据自身的组装与 ProviderSet
  - `sqlc.yaml`：首次建表时创建
  - `internal/conf/conf.proto` / `configs/config.yaml`：数据相关字段（`Data`、DSN），保留 server 配置

**interface 输入与输出**

- 输入：`<app>`、`--downstream <app>.<RpcService>...`；不提供 `--all`。
- 输出，按下游 RPC 服务：
  - `biz/repo.go`：视图结构体 + 下游 Repo 接口
  - `data/<downstream>.go`：gRPC client/conn、方法实现、`toBiz` 转换
  - `data/data.go`：数据自身的组装与 ProviderSet
  - `internal/conf/conf.proto`：`Clients` 字段
  - `configs/config.yaml`：endpoint
- interface 应用不生成表 CRUD。

### 3.4 `gen api`

- 输入：`<app>`；`--all` 或 `--proto <path>...`。
- `--all` 时：
  - 先为 `biz/repo.go` 中没有对应 proto 的 Repo 生成标准 CRUD proto（service app，带 `// repo:` 注解）；
  - 再处理 `api/<app>/v1/*.proto` 的全部 service。
- `--proto` 时只处理指定文件，不生成新 proto。
- 简单 CRUD 的 proto 只由 **service app** 生成，输入是 `biz/repo.go` 的结构体与 Repo 接口；interface app 的本地 proto 手写。
- 对每个 RPC：
  - **有注解** `// repo: StoreRepo.FindByID`：
    - 校验 `biz/repo.go` 中存在该接口与方法；不存在直接报错。
    - 生成 `service/<service>.go` 的转换与调用。
    - 生成 `biz/<service>.go` 的 usecase 方法，方法体调用对应 Repo 方法。
    - 链路到 Repo 接口为止；`data/<table>.go` 的实现归 data 模块。
  - **无注解**：按复杂业务处理，生成可编译的 TODO 骨架，不生成 Repo 调用。
- CRUD 约定：
  - `Create<X>`：请求实体 → `Create(ctx, *X)`
  - `Get<X>`：请求 id → `FindByID(ctx, id)`
  - `List<X>s`：`page_size` + `page_token`，keyset 按主键；Repo `List(ctx, Filter)`
  - `Update<X>`：实体 + `update_mask`；service 先 Get，再 `fieldmask.Update`，再 `Update(ctx, *X)`
  - `Delete<X>`：请求 id → `Delete(ctx, id)`
- 批量更新 `biz/biz.go`、`service/service.go`、`server` 注册；按 service/method 排序。
- 只补缺失方法，不覆盖已有方法体。
- api 不写 `data/`，也不写 conf/config；只读 `biz/repo.go` 的接口。

## 4. 文件归属

| 模块 | 拥有的文件 | 批量命令 |
| --- | --- | --- |
| data | `biz/repo.go`、`data/<table>.go`、`data/<downstream>.go`、`data/queries/*.sql`、`sqlc.yaml`、`data/data.go`、`internal/conf/conf.proto`、`configs/config.yaml`（数据相关字段） | `gen data <app> --all` / `--downstream` |
| api | `api/<app>/v1/*.proto`、`biz/<service>.go`、`service/<service>.go`、`server/*`、`biz/biz.go`、`service/service.go` | `gen api <app> --all` |

- 文件级归属，不是目录级：`data/data.go` 归 data；`data/<resource>.go` 也归 data；api 不写 `data/`。
- api 只读 `biz/repo.go` 的接口与结构体；不写 conf/config。data 不写 api 文件；写数据相关 conf/config，保留 server 配置。
- `app new` 拥有应用骨架、`deploy/compose/services/<name>.yml` 与本单元编译产物（`conf.pb.go`、`api/<name>/v1/*.pb.go`、`cmd/wire_gen.go`）；`new` 不复制这些；data/api 批量不改应用骨架与 Compose 片段。
- `biz/repo.go` 每服务一个：`app/<layer>/<svc>/internal/biz/repo.go`；放领域结构体 + Repo 接口。
- `biz/repo.go` 不是 DTO；DTO 转换在 `service`。

## 5. 注解

- 形式：proto RPC 注释

  ```proto
  // repo: StoreRepo.FindByID
  rpc GetStore(GetStoreRequest) returns (GetStoreResponse);
  ```

- 与现有 `// perm:` 注释风格一致。
- 生成器读取注解；接口或方法不存在时直接报错。
- 无注解端点按复杂业务处理，只生成 TODO 骨架。

## 6. 批量与幂等

- data 与 api 都能按表 / 按 service 批量执行。
- 输出按表名、service 名、方法名排序。
- 只补缺失文件与方法；已有实现不覆盖。
- `biz/repo.go` 采用追加式生成：只追加缺失的结构体、接口、方法；手写类型可直接写在 `repo.go`，不建 `repo_custom.go`。schema 变更只报告差异，不自动改已有声明。
- service 应用：data 先跑（产出 `biz/repo.go` 与 `data/data.go`），api 后跑；data 单独可编译。
- interface 应用：`Clients` 字段与 endpoint 由 data 写入，`data/data.go` 的引用与配置点同源，data 单独可编译。

## 7. 测试

- 单元：名称校验、注解解析、文件归属、追加式 AST、主键/类型映射、Compose 片段、命令解析。
- golden：`new` 项目骨架（排除、改写、`tools/kratos-kit/templates/**` 不复制）、`app new` service/interface 源文件树（含 Compose）；编译产物只断言存在，不进入 golden。`gen data`（fixture `models.go` + 约定）、`gen api`（有/无注解、keyset、update_mask、自动补 CRUD proto）。
- 集成：生成到临时目录，`go build ./...`（或 `go vet`），二次执行幂等，`--check` 通过/漂移失败，`--dry-run` 不写。
- `app new` 后在生成项目里执行 `go build ./...`；`make gen && make build` 作为 layout 侧验收。
- sqlc 依赖：单元测试用 fixture `models.go`；需要 sqlc 的集成测试在 sqlc 缺失时跳过。
- 本仓库用 `go build ./...` / `go test ./...`；不接 CI。

## 8. 验收场景

1. `new --layout` 生成项目骨架：`api/`、`app/`、`deploy/compose/services/` 为空；`tools/kratos-kit/templates/` 不存在，`tools/` 下其他文件照常复制。
2. `app new <name> --service` / `--interface` 生成单元骨架、conf/config、Compose 片段与本单元编译产物；在生成项目里 `go build ./...` 通过，`make gen && make build` 通过。
3. 新增表后 `gen data <app> --all`：首次建表生成 `sqlc.yaml` 与 `queries/`；`biz/repo.go`、`data/*`、`data/data.go` 可编译。
4. `gen api <app> --all`：
   - 先为缺失的 Repo 生成 CRUD proto；
   - 有注解的 RPC 生成 service → usecase → Repo 调用链；
   - 无注解的 RPC 生成 TODO 骨架；
   - `biz/repo.go` 中缺少注解目标时报错。
5. data 不写 api 文件；api 不写 `data/`；两边分别执行不修改对方文件。
6. 批量重复执行不产生重复方法或重复 ProviderSet 条目。
7. 手写的领域类型/接口写在 `repo.go` 后，重复执行 `gen data` 不丢失。
8. interface 应用 `gen data` 单独执行：`Clients` 字段、endpoint、`data/data.go` 组装齐全，可编译。
9. `--dry-run` 不写文件；`--check` 在漂移时非零退出。
10. 同名应用跨层或任一输出根已存在时 `app new` 失败；service 传 `--http-port`、interface 传 `--grpc-port` 报错。
