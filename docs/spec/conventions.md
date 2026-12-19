# 文件归属、批量与幂等

## 文件归属

| 模块 | 拥有的文件 | 批量命令 |
| --- | --- | --- |
| app new | 核心骨架、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile`、项目 `go.mod` 的骨架运行库基线 `require` 条目、元数据 app 条目、初始编译产物 | `app new` |
| layout | `go.mod` / `go.sum` 的 toolchain 与 `tool` 指令基线（Go 版本、`tool` 指令及工具 module 版本），`mise.toml` 工程级工具 | `project new`（复制） |
| 组件 | `internal/data/<component>.go`、`internal/server/<component>.go`、`internal/observability/<component>.go`、`internal/conf/conf_<component>.proto`（含 `conf_grpc_client.proto` 的 Clients 壳）、`conf.proto` 的 import/字段（含按需创建的 `Data` 消息、`Clients` / `Auth` / `Tracing` 字段）、`config.yaml` 的 data / clients / auth / tracing 段、`internal/data/data.go` / `wire.go` / `main.go` / server 装配缝（`server-params`、`server-providers`、`middleware-*`；MQ 另有 `app-params` / `app-servers` 与只写一次的 `internal/data/rocketmq_handlers.go` 用户桩）、组件声明的 `go.mod` / `mise.toml` 条目 | `app component add` |
| data | `biz/repo.go`、`internal/data/<table>.go`、`internal/data/queries/*.sql`、`internal/data/data.go` 的 ProviderSet 条目、下游 `internal/data/<service>.go` 与 `Data` 的强类型字段、`Clients` 下游 message/字段与 endpoint | `gen data` |
| api 契约 | `api/<app>/v1/*.proto` | `gen proto` |
| api 链路 | `biz/<service>.go`、`service/<service>.go`、`server/*`、`biz/biz.go`、`service/service.go` | `gen api` |

- 文件级归属，不是目录级：`internal/data/data.go` 的骨架归 app new，组件与 data 只改自己的装配项；`internal/data/<resource>.go` 归组件或 data。
- `go.mod` / `go.sum` 的 toolchain 与项目级 `tool` 指令基线归 layout（随 `project new` 复制）；应用骨架运行库基线 `require` 归 `app new`（缺失才写、已有条目保留）；组件只追加自己声明且缺失的 `require` / `tool` 条目。传递依赖与 direct / indirect 标注由 `go mod tidy` 派生，不算归属；组件不覆盖已有版本。
- `internal/server/*.go` 的骨架归 app new；组件只在 `server-params` / `server-providers` / `middleware-*` 标记处追加，`gen api` 只加 service 注册与构造器参数（参数插在 `server-params` 之前）。
- api 契约与 api 链路都只读 `biz/repo.go` 的接口与结构体；`gen proto` 写 proto，`gen api` 不写 proto；两者都不写 conf/config，不写 `data/`。
- data 不写 api 文件；组件已安装 conf/config 的 schema，表模式不再改。下游模式由 gen data 追加 `Clients` 下游 message/字段、endpoint 与强类型 `Data` 字段；`Data` 不使用连接 map。
- 编译产物（`conf*.pb.go`、`*.pb.go`、`wire_gen.go`）由 `app new`、`gen api`、`app component add`、`gen data` 在 proto、配置或装配缝变化后跑 buf / wire 生成并纳入回滚。`gen proto` 只写 proto 源码，不跑工具；`*.pb.go` 由随后的 `gen api` 生成。
- `biz/repo.go` 每服务一个：`app/<layer>/<svc>/internal/biz/repo.go`；放领域结构体 + Repo 接口。不是 DTO；DTO 转换在 `service`。

## 批量与幂等

- data、proto 与 api 都能批量执行：按表、按 Repo、按 proto service；输出按表名、Repo 名、service 名、方法名排序。
- 只补缺失文件与缺失方法；已有实现不覆盖（`app component add` 的已登记部分缺项状态也只补缺项）。
- `biz/repo.go` 采用追加式生成：只追加缺失的结构体、接口、方法；手写类型可直接写在 `repo.go`，不建 `repo_custom.go`。schema 变更只报告差异，不自动改已有声明。
- service / admin 应用：`app component add postgres sqlc` → `gen data` → `gen proto` → `gen api`；data 先跑，契约其次，链路最后；data 单独可编译，proto 只写源码。
- interface 应用：`app component add grpc-client` → `gen data --downstream`；`Clients` 壳与 endpoint 同源，适配器按 RPC service 命名并各自独占连接，data 单独可编译。
- `app component add` 的四种安装状态见 [component.md](component.md)；重复执行不产生重复文件、字段或 ProviderSet 条目。
- 元数据只在命令成功结束后写入；失败不得留下半登记的 app 或组件。
