# 测试策略

## 单元测试

- 名称校验、注解解析、文件归属、追加式 AST、主键/类型映射、Compose 片段、命令解析。
- 元数据读写与规范化、组件清单校验、工具声明与多组件合并、装配缝插入、proto 文件头/import/字段号合并、安装状态、版本策略、路径逃逸、`app list --check` 漂移、Dockerfile 渲染。
- `Data` 消息按需创建（骨架无 Data，首个数据组件创建，后续组件幂等）；下游适配器按 RPC service 命名、同名升级、`Data` 无连接 map。
- MQ 组件：`Envelope` 编解码（protobuf 与 JSON，payload 在 JSON 中均为 base64）、订阅校验与按 group 聚合、消费者 `Start` 失败传播、生产者惰性构造/启动与失败重试、`app-params` / `app-servers` 装配缝插入与订阅桩不覆盖。

## golden 测试

- `project new` 项目骨架（内建 layout 默认、外部 layout 覆盖、排除、改写、`tools/kratos-kit/templates/**` 不复制、layout 元数据不复制、`kratos-kit.toml`）。
- `app new` service/admin/interface 核心树（含 Dockerfile、Compose、最小 `data.go`、conf 标记；admin 复用 service 模板，仅路径与层名不同）。
- `project init`。
- `app component add` v1 组件（含 logging / tracing / auth 的层过滤与中间件顺序）。
- `app list` 表格与 JSON。
- `gen data`（fixture `models.go` + 约定）。
- `gen proto`（标准 CRUD proto、按 service 判定存在性、create-only）。
- `gen api`（有/无注解、keyset、update_mask）。

## 内建 layout 快照

- 内建 layout 快照与 `layout/` 一致性测试：快照过期时提示运行 `go generate ./internal/layout`。

## 集成测试

- 生成到临时目录，`go build ./...`（或 `go vet`），二次执行幂等，`--check` 通过/漂移失败，`--dry-run` 不写。
- 模拟 buf/wire 失败验证回滚；验证 stale `conf.pb.go` 能被 `--check` 发现。
- `app new` 后在生成项目里执行 `go build ./...`；`make gen && make build` 作为 layout 侧验收。
- sqlc 依赖：单元测试用 fixture `models.go`；需要 sqlc 的集成测试在 sqlc 缺失时跳过。
- 本仓库用 `go build ./...` / `go test ./...`；不接 CI。
