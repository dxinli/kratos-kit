# `gen data` 实现规格

## 分派与前置条件

- data 生成按组件分派：必须已安装一个声明 `generator = "data"` 的组件（v1 是 `sqlc`），且其依赖（`postgres`）已安装；否则报错并打印确切的 `app component add` 命令。
- 找不到或找到多个数据生成组件都报错。
- 组件已经安装数据相关 conf/config；`gen data` 表模式不修改 `conf.proto` / `config.yaml`。
- `gen data` 不写、不重新渲染、不检查 `docs/`；文档只由显式 `docs render` 刷新。

## schema 读取（service / admin）

- schema 读取分两步：kit 先扫描 `migrations/*.sql` 的 `CREATE TABLE`，再从 `sqlc` 生成到 `internal/data/sqlcgen/models.go` 的模型读取列、Go 类型与可空性；默认 `sqlc.yaml` 已设置 `schema: migrations`、`emit_pointers_for_null_types: true`，通过 `go tool sqlc generate` 运行。
- 迁移文件是单文件 goose 格式：`<5 位序号>_<topic>.sql`（如 `00001_init.sql`、`00002_stores.sql`），`-- +goose Up` 与 `-- +goose Down` 写在同一个文件，不拆成 `.up.sql` / `.down.sql`；kit 只读 Up 段，sqlc 识别 goose 注解后只按 Up 建 schema。`migrations/`、`sqlc.yaml`、`internal/data/queries/` 由 `app component add sqlc` 创建；表迁移由人编写。`gen data` 不创建 `sqlc.yaml`。v1 项目的 `.up.sql` 文件仍可读取，`.down.sql` 跳过。
- 表名从 migrations 的 `CREATE TABLE` 扫描；列、Go 类型、可空性从 `internal/data/sqlcgen/models.go` 读取。
- 不引入 `pg_query_go`、不连接 PG。
- 不符合约定的表（复合主键、找不到主键）直接报错，Repo 手写。

## 主键与类型约定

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

## service / admin 输入与输出

- 输入：`<app>`；`--all` 或 `--table <t>...`。
- 输出，按表：
  - `biz/repo.go`：领域结构体 + Repo 接口
  - `internal/data/<table>.go`：完整 CRUD 实现（与 data.go 同包，wire 的 ProviderSet 同包引用，避免跨包循环）
  - `internal/data/queries/<table>.sql`：sqlc 查询
  - `internal/data/data.go`：数据自身的 ProviderSet 条目
  - 编译产物：跑 `sqlc generate` 与 `wire` 更新 `internal/data/sqlcgen/**` 与 `cmd/wire_gen.go`
- 不写 `conf.proto` / `config.yaml`；`Data.Database` 与 `data.database` 由 postgres 组件负责。

## interface 输入与输出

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

## 执行顺序与回滚

- 表模式：计划查询 → 快照 → 写查询 → `sqlc generate` → 基于生成模型重规划实现 → 写剩余文件 → `wire` → `go build ./...`；任一步失败恢复 app 目录快照。
- 下游模式：计划适配器与装配项 → 快照 → 写盘 → 工具预检 → `buf generate --path`（仅 conf 变更时）→ `wire` → `go mod tidy` → `go build ./...`；任一步失败恢复 app 目录快照。
