# 能力规则包：service-data

本文件约束数据层结构、数据组件、迁移、数据生成、事务、仓储形态与集成测试；条目编号稳定。

## 1 数据组件与配置

- **DATA-db-01**：`postgres` 组件装配 `Data.database`（`conf_postgres.proto` 的 `Database` 消息，字段号 1；`config.yaml` 的 `data.database`）；`Database.source`（DSN）与 `conn_max_lifetime` 必填，连接池参数由 protovalidate 约束；DSN 由环境变量注入，启动校验失败即退出。
- **DATA-db-02**：`redis` 组件装配 `Data.redis`（`Redis` 消息，字段号 2；`data.redis`）；`addr` 必填并由环境变量注入，启动时 ping 探测失败即退出；Redis 只放可丢数据，不能作为业务数据权威。
- **DATA-db-03**：首个声明 `Data` 字段的数据组件安装时创建共享 `message Data` 与 `Data data = 2`（`required = true`），后续数据组件只追加字段；`Bootstrap` 字段号 1、2 保留给 `server`、`data`，组件字段从 3 起。
- **DATA-db-04**：数据组件不提供“装了但禁用”态（无 `enabled: false`，不用空配置表示禁用）；不需要的组件不安装；允许运行期不可用的依赖使用惰性客户端，不用空配置。
- **DATA-db-05**：`postgres`、`redis` 属于同步存储，在启动时连接与探测，失败即退出；配置校验通过后直接使用，不设空值或 nil 兜底分支。
- **DATA-db-06**：领域服务的 `Database.ConnLifetime()` 等派生方法追加到 `internal/conf/helpers.go` 既有文件，不为组件另建 helper 文件。
- **DATA-stack-01**：不引入 PG 行级安全（RLS）、独立调度服务或多级进程内业务缓存；数据隔离用 Repo 签名与测试保证，定时任务以 PG 租约在服务内执行，业务数据不进入进程内缓存。

## 2 迁移与 sqlc

- **DATA-mig-01**：表模式以 `migrations/*.sql` 为唯一 schema 源；迁移文件为单文件 goose 格式 `<5 位序号>_<topic>.sql`（如 `00001_init.sql`），`-- +goose Up` 与 `-- +goose Down` 写在同一个文件，不拆成 `.up.sql` / `.down.sql`；sqlc 只按 Up 段建 schema。
- **DATA-mig-02**：`sqlc.yaml` 设置 `schema: migrations`、`queries: internal/data/queries`、`engine: postgresql`、`emit_pointers_for_null_types: true`；`sqlc` 与 `goose` 由 `sqlc` 组件的 Go module `tool` 声明，调用一律经 `go tool sqlc` / `go tool goose`，不写 `mise.toml`。
- **DATA-mig-03**：迁移作为独立发布步骤执行（`make migrate` 对全部有 `migrations/` 的领域服务运行 goose，单服务在应用目录运行）；应用进程不自动迁移。
- **DATA-sqlc-01**：表结构、查询与模型由 `sqlc generate` 生成到 `internal/data/sqlcgen`；除已选定的 sqlc 生成物外，不引入生成的 DAO / handler / 校验代码。
- **DATA-gen-01**：表模式先安装 `sqlc` 组件，再运行 `kratos-kit gen data <app> --all|--table <t>...`；生成器只读 migrations 的 `CREATE TABLE` 与 `sqlcgen/models.go`，不连接 PG、不引入 `pg_query_go`；不符合约定的表（复合主键、找不到主键）报错并手写 Repo。

## 3 生成物、事务与仓储

- **DATA-gen-02**：`gen data` 按表生成：`biz/repo.go` 的结构体与 Repo 接口、`internal/data/<table>.go` 完整 CRUD、`internal/data/queries/<table>.sql`、`internal/data/data.go` 的 ProviderSet 条目，并运行 `sqlc generate` 与 wire；已有实现不覆盖，schema 变更只报告差异。
- **DATA-gen-03**：`gen data` 表模式执行顺序：计划查询 → 快照 → 写查询 → `sqlc generate` → 基于生成模型重规划 → 写剩余实现 → wire → `go build ./...`；失败恢复 app 目录快照；不写、不渲染、不检查 `docs/`。
- **DATA-gen-04**：主键为 `id` 或 `<单数表名>_id`；时间列统一为 `*time.Time`（proto 为 `google.protobuf.Timestamp`）；enum 先按 `string` 映射，复杂枚举手写；可空标量映射为 `*T`。
- **DATA-tx-01**：事务通过 `Tx` 暴露给 `biz`，写路径与业务状态在同一事务内完成；事务边界由 `biz` 用例决定，`data` 只提供事务能力与仓储实现。
- **DATA-repo-01**：复杂写路径手写，读/CRUD 可由生成物提供；每个仓储实现一个文件，具体实现类型不导出。
- **DATA-repo-02**：`biz/repo.go` 每服务一个，放领域结构体与 Repo 接口，不是 DTO；DTO 转换在 `service`。`biz/repo.go` 采用追加式生成：只追加缺失的结构体、接口、方法，手写类型直接写在 `repo.go`，不建 `repo_custom.go`。
- **DATA-data-01**：领域服务的 `internal/data/data.go` 只做装配（包注释、`Data`、`NewData`、`Close`、`ProviderSet`），不放具体查询；`Data` 不使用连接 map。
- **DATA-test-01**：PG 集成测试覆盖 `data` 与跨服务事务，连接真实 PostgreSQL；每包使用独立测试库，先跑 goose 迁移；命令 `make test-integration`。
