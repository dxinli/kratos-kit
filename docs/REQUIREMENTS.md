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
- 本阶段不接入 CI 门禁。
- `app new` 不执行项目级 `make gen`，只生成自己单元的编译产物。
- 项目骨架默认来自 kratos-kit 仓库内的内建 layout；外部 `--layout` 可选覆盖。
- v1 不支持 `app component remove`、项目级模板覆盖、外部组件安装（不暴露 `--from`）。
- 不维护组件版本清单；依赖与工具版本以 `go.mod` / `mise.toml` 为准。
- 应用骨架模板与组件目录内嵌在 kratos-kit；layout 不携带应用模板与组件工具。

## 3. 命令语法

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

## 4. 通用行为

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
- 元数据缺失时，除 `project new` 与 `project init` 外的 app 相关命令报错并提示先运行 `project init`。

## 5. 验收场景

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
