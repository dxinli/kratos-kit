# kratos-kit 代码生成工具需求

## 1. 目标

在本仓库实现 `kratos-kit`，模块 `github.com/dxinli/kratos-kit`，使用 `cobra` + `pflag`。

提供以下能力：

- 新项目 / 新应用骨架：`project new`、`app new`。
- 项目登记与组件：`project init`、`app list`、`app component list/add`。
- preset（预设）与 blueprint（蓝图）：声明式推荐组合、结构化项目声明、校验与确定性编排。
- 规则与文档：核心规则 + 按能力激活的规则包、完成态文档确定性渲染（含 Mermaid 架构图），文档创建后归消费者所有。
- 数据层、契约与 API 层代码生成：`gen data`、`gen proto`、`gen api`。
- skill 交付：随 kit 发布的 `/init-project` skill（全局/工作区安装）与非交互 CLI；跨 agent 回退。
- 组件以模板形式随 kit 发布；外部组件协议保留，v1 不启用。preset 与能力规则包源在 kit 侧，不进入 layout 或消费者项目。

生成器只处理可推导的简单 CRUD；复杂业务（join、聚合、多下游组合）生成可编译骨架，业务逻辑手写。

## 2. 非目标

- 不生成复杂业务逻辑。
- 不生成前端项目骨架（React/Vue/Flutter 等）：前端只在 blueprint 中声明并进入架构图与契约消费关系。
- 不提供交互式 CLI wizard / 提示；CLI 始终非交互，交互访谈由 agent skill 完成。
- 不在 `app new` / `component add` / `gen *` 时自动同步文档；文档刷新只由显式 `docs render` 触发且默认不覆盖已有文档。
- 不自动迁移已有消费者项目或改写其文档；preset/docs 渲染由消费者显式 opt-in。
- 当前仓库不提供 CI workflow；提交前诊断与验收不依赖 CI。
- `app new` 不执行项目级 `make gen`，只生成自己单元的编译产物。
- 项目骨架默认来自 kratos-kit 仓库内的内建 layout；外部 `--layout` 可选覆盖。
- v1 不支持 `app component remove`、项目级模板覆盖、外部组件安装（不暴露 `--from`）。
- 不维护组件版本清单；依赖与工具版本以 `go.mod` / `mise.toml` 为准。
- 应用骨架模板、组件目录、preset 与能力规则包内嵌在 kratos-kit；layout 只保留项目骨架、通用本地开发/生成/安装钩子入口与核心文档/核心规则；组件的项目级贡献（dev compose/env/脚本、gen 模板/文件/脚本、setup 脚本）由组件目录声明并随组件安装写入，preset 只选择组件。

## 3. 命令语法

```text
kratos-kit project new <dir> [--layout <path|url>] [--ref <ref>] --module <path> [--name <project>] [--env-prefix <PREFIX>]
  [--preset <name|path|url>] [--preset-ref <ref>] [--blueprint <path>] [--adr-dir <dir>]
  [--dry-run] [--resume] [--json]
kratos-kit project init [--layout <path|url>] [--ref <ref>] [--reconcile]
kratos-kit preset list [--json]
kratos-kit preset show <ref> [--preset-ref <ref>] [--json]
kratos-kit blueprint validate [<path>] [--preset <ref>] [--preset-ref <ref>] [--adr-dir <dir>] [--json]
kratos-kit blueprint plan [<path>] [--preset <ref>] [--preset-ref <ref>] [--adr-dir <dir>] [--project <dir>] [--json]
kratos-kit docs render [--blueprint <path>] [--preset <ref>] [--preset-ref <ref>] [--force] [--dry-run] [--json]
kratos-kit docs check --adr [--adr-dir <dir>] [--json]
kratos-kit skills install [--scope global|workspace] [--agent claude|agents|all] [--dir <workspace-root>] [--force] [--dry-run] [--json]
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
- `gen data` / `gen proto` / `gen api` 是独立子命令；旧的层级开关不再提供。
- `<app>` 必填且全局唯一；按 `app/service/<app>` / `app/admin/<app>` / `app/interface/<app>` 定位，命中不止一个时报错；不接受 `--layer`。
- `app new <name>` 的 `<name>` 全局唯一；目标 `app/<layer>/<name>`、`api/<name>`、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile` 任一存在即失败。
- `app new` 的 `--service` / `--admin` / `--interface` 三选一且必填；同时给出或都不给报错。
- `--table` / `--downstream` / `--repo` / `--proto` 使用 `StringSlice`，可重复指定；涉及的选择方式恰好一种。
- interface 的 data 只支持 `--downstream`；`gen proto` 只适用于 service / admin 应用。
- `--dry-run` 只打印计划；`--check` 不写，漂移时非零退出。二者互斥。
- `--adopt` 只用于 `app component add`：登记已有安装并补装配缝，不重写叶子文件。
- `gen data` / `gen proto` / `gen api` 的 `Long` 与 `Example` 说明生成物，并给出 `--all`、`--table` / `--downstream`、`--repo`、`--proto` 示例。
- 元数据缺失时，除 `project new` 与 `project init` 外的 app 相关命令报错并提示先运行 `project init`；`app component list` 无 `<app>` 时的目录查询不要求项目元数据。
- 新命令（preset/blueprint/docs/skills）均非交互、不稳定依赖 TTY，支持 `--json` 与稳定错误码；写命令支持 `--dry-run`、失败回滚与幂等。
- `project new --preset --blueprint` 展开为既有原子命令（`app new`、`app component add`、初始文档渲染）；步骤成功后写元数据，部分失败保留已完成前缀并可 `--resume`。
- 文档只在 `project new` 初始创建与显式 `docs render` 写入；`app new` / `component add` / `gen *` 不写 `docs/`；`docs render` 默认跳过已存在文件，`--force` 才覆盖受管渲染输出。消费者自写文档不在 kit 读取/校验/覆盖范围；`docs check --adr` 只检查带 frontmatter 的 ADR，缺失 frontmatter 的文件跳过。
- 元数据保持 `schema = 1`；preset 来源是可选的 `[project].preset` / `preset_ref` / `preset_commit` 字段；无 preset 的旧项目行为不变、不强制迁移。消费者从旧模式显式 opt-in 到 preset/blueprint/docs render 的说明见 `docs/migration.md`。

## 5. 验收场景

1. `project new` 缺省使用内建 layout、显式 `--layout` 使用外部 layout，生成项目骨架：`api/`、`app/`、`deploy/compose/services/` 为空；`tools/kratos-kit/templates/` 不存在；layout 自带的 `kratos-kit.toml` 不复制；写出的元数据含 project 与 layout（内建为 `layout = "builtin"`，无 ref/commit）。
2. `app new <name> --service` / `--admin` / `--interface` 生成核心骨架、conf/config、Compose 片段、Dockerfile、最小 `data.go`、本单元编译产物与元数据条目；`admin` 除目录 `app/admin/<name>` 与元数据 `layer = "admin"` 外与 service 一致（同 gRPC 端口、同文件集合与内容路径替换）；`conf.proto` 不含 Data 消息或 Data 字段；在生成项目里 `go build ./...` 通过。
3. `project init` 在已有 layout 项目写出元数据；`app list` 能列出应用；`app list --check` 在目录缺失或组件缺文件时非零退出。
4. `app component add <app> postgres sqlc`：自动带 postgres；生成 `conf_postgres.proto`、`internal/data/postgres.go`、`Data.Database`、`data.database`、`sqlc.yaml`、单文件 goose 迁移 `migrations/00001_init.sql`、`internal/data/queries/`、`deploy/compose/dev/postgres.{yml,env,sh}`、`deploy/compose/dev/sqlc.sh` 与 `script/gen.d/sqlc.sh`；`go.mod` 增加 sqlc 与 goose 的 `require` 以及两条 `tool` 指令，不写 `mise.toml`；`go build ./...` 通过；重复执行幂等；元数据记录组件。
5. 组件层限制：interface 加 postgres、service 加 grpc-client 报错；`sqlc` 自动解析 `postgres`；循环依赖报错。
6. `gen data <app> --all`：不修改 conf/config；生成 `biz/repo.go`、`internal/data/<table>.go`、queries、ProviderSet 条目；跑 wire 后可编译。
7. `gen proto <app> --all`：为缺失的 Repo 生成标准 CRUD proto；只写源码，不跑 buf，不产生 `*.pb.go`；已有对应 proto service 的 Repo 跳过；重复执行幂等。
8. `gen api <app> --all`：处理全部 proto；跑 buf + wire；有注解生成 service → usecase → Repo 链路，无注解出 TODO 骨架；没有 proto 时提示先跑 `gen proto`。
9. `app component add <app> grpc-client` 后 `gen data <app> --downstream fulfillment.StoreService`：安装完壳即可启动（`clients: {}`）；生成 `Clients` 强类型字段、endpoint、`Data.store` 与 `store.go`，适配器独占连接；同名 service 升级为 `<downstream>_<service>.go`；data 单独可编译。
10. `app list --check` 不把 port/image 与 conf/compose 的值差异当漂移；只在登记表与文件系统结构不一致时失败。
11. 安装失败（模拟 buf / wire / go build 失败）回滚文件与元数据；`--dry-run` 不写；`--check` 不写且能发现漂移。
12. 版本策略：`go.mod` / `mise.toml` 已有版本保持不变；缺失时写入默认版本（Go 工具写 `require` + `tool`，非 Go 工具写带 backend 的 mise spec）；低于最小版本时报错。
13. v1 不暴露外部组件 `--from`；`component.toml` 保留外部组件来源字段预留，当前元数据只写 `source = "embedded"`。
14. 同名应用跨层或任一输出根已存在时 `app new` 失败；service / admin 传 `--http-port`、interface 传 `--grpc-port` 报错；`--service` / `--admin` / `--interface` 多选或全不选报错。
15. `app component add <app> rocketmq`（service / admin）：自动通过 `Data` 字段 3 创建/追加 `RocketMQ` 配置（`data.rocketmq`，endpoint/access_key/access_secret 必填），安装 `internal/data/rocketmq.go` 与只写一次的 `internal/data/rocketmq_handlers.go` 桩，经 `app-params` / `app-servers` 把消费者挂进 `newApp`；interface 加 `rocketmq` 报错；缺少 `data.rocketmq` 或空凭据时 `Bootstrap.Validate()` 启动失败；重复执行幂等且不覆盖已编辑的订阅桩。
16. `preset list/show [--json]`（内建 default/minimal 与外部本地路径/git URL、`extends` 继承、校验与只读）；`blueprint validate/plan [--json]` 在任何写入前报告 schema/名称/层/组件/依赖环/端口冲突/悬空 ADR 引用并在合法时给出确定性步骤计划。
17. `project new --preset default --blueprint blueprint.toml`（service/admin/interface、依赖、组件、前端、外部系统、数据所有权）生成骨架、应用、组件、元数据与完成态文档（Mermaid 架构图）；`--dry-run` 不写；`minimal` 只生成骨架与核心规则；失败按步骤回滚并可 `--resume`。
18. 生成项目文档不含 preset/规则包源、模板槽位、条件规则原文、未激活规则包或生产视角内容；`AGENTS.md` 只路由核心规则并静态指向规则索引，`docs/agents/rules/README.md` 只列当前激活规则包与任务路由（组件/层/preset extra_packs 激活）。
19. `docs render` 默认不覆盖已有文档，`--force` 才覆盖受管渲染输出；`app new` / `component add` / `gen *` 不触碰 `docs/`；消费者自写文档不影响任何 kit 命令；`docs check --adr` 只检查带 frontmatter 的 ADR 并跳过自由格式文档。
20. `skills install` 支持 workspace（默认，项目根）/global 与 claude/agents 目标，只更新清单内 kit 资产；skill 流程通过非交互 JSON 命令完成访谈→ADR→blueprint→dry-run→生成→校验，不直接写元数据或生成结构。
21. 旧 `schema = 1` 项目（无 preset、外部 `--layout`）升级 kit 后所有既有命令与元数据解析不变；显式 `docs render --preset` 才记录 preset 来源并渲染文档。
22. `app component add <interface-app> client-contract`：写入 `buf.gen.client.yaml`、`clients/packages/types/package.json`、`pnpm-lock.yaml`、`script/gen.d/client-contract.sh`、`script/setup.d/client-contract.sh` 与 `mise.toml` 的 `protoc-gen-openapi` 工具；`make gen` 的组件阶段按 `app/interface/*` 生成 TS/OpenAPI；layout 不含 `buf.gen.client.yaml`、`clients/packages/types`、`mise.toml` 客户端生成器、sqlc/goose 生成命令或 `migrations/` 发现逻辑；compose/env/gen/setup 贡献均由组件安装生成。
