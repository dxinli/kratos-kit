---
paths:
  - "internal/command/gen/data/**"
---

# gen data 域规则

实现规格：`docs/spec/gen-data.md`；文件归属见 `docs/spec/conventions.md`；术语查 `GLOSSARY.md`（数据单元、数据后端、领域结构体、Repo 接口、下游适配器、sqlc 模型、主键约定）。

- data 生成按组件分派：必须已安装声明 `generator = "data"` 的组件（v1 是 `sqlc`）及其依赖（`postgres`）；否则报错并打印确切的 `app component add` 命令；找不到或找到多个都报错。
- 表模式不得修改 `conf.proto` / `config.yaml`；`Data.Database` 与 `data.database` 归 postgres 组件。
- schema 只通过 sqlc 读 migrations 的 Up 段（单文件 goose，不拆 `.up.sql` / `.down.sql`）；不接 PG、不用 `pg_query_go`；`gen data` 不创建 `sqlc.yaml`；通过 `go tool sqlc generate` 运行。
- 主键、类型映射与默认值约定按 spec；找不到主键、多个主键或复合主键直接报错，不猜测。
- 表实现与 `data.go` 同包（wire 同包引用，避免跨包循环）；`biz/repo.go` 追加式生成，不覆盖已有声明，不建 `repo_custom.go`。
- interface 下游模式需要 `grpc-client`；适配器按 RPC service 命名并独占连接，`Data` 用强类型字段不用连接 map；同名 service 升级为 `<downstream>_<service>.go`；复杂 message 字段先用 `any` 保证骨架可编译。
- 验证：`go test ./...`；表模式单元测试用 fixture `models.go`；需要 sqlc 的集成测试缺失时跳过；生成后跑 wire 并可编译。
