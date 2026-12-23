# 文件归属、批量与幂等

## 文件归属

| 模块 | 拥有的文件 | 命令 |
| --- | --- | --- |
| layout（kit 侧源；项目骨架） | 工程骨架文件（Makefile、脚本、buf 配置、CI、工具配置、通用 dev compose 入口、目录 README）、核心文档与核心规则源、ADR README/模板源、通用术语、静态 `AGENTS.md` 核心路由源、通用 `script/gen.d` / `script/setup.d` 调度入口；`go.mod` / `go.sum` 的 toolchain 与 `tool` 指令基线，`mise.toml` 工程级工具 | `project new` 复制/改写骨架并作为文档渲染核心源 |
| preset / 规则包（kit 侧源；不进入项目） | 内建/外部 preset 目录（`preset.toml`、文档模板）、内建能力规则包源；只读解析，不复制到消费者项目 | `preset list/show`、`project new`、`docs render` |
| 项目文档（初始创建后归消费者） | 受管渲染输出：`docs/spec/architecture.md`、`docs/spec/project-management.md`、`README.md`、`AGENTS.md`、规则索引 `docs/agents/rules/README.md`、核心规则、激活规则包 `docs/agents/rules/packs/<pack>.md`、`docs/adr/README.md`、`docs/adr/_template.md`、`GLOSSARY.md`、`docs/spec/README.md`、`CLAUDE.md`；均带所有权头 | 仅在 `project new` 初始创建与显式 `docs render` 写入（默认跳过已存在，`--force` 覆盖） |
| 消费者文档 | `blueprint.toml`、`docs/adr/<NNNN>-*.md`、任何自写 `docs/**`（如数据模型 spec）；kit 只读蓝图与 ADR frontmatter（显式 `docs check --adr`/渲染索引），不生成、不编辑、不覆盖、不删除 | 消费者/agent 维护 |
| app new | 核心骨架、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile`、项目 `go.mod` 的骨架运行库基线 `require` 条目、元数据 app 条目、初始编译产物 | `app new` |
| 组件 | `internal/data/<component>.go`、`internal/server/<component>.go`、`internal/observability/<component>.go`、`internal/conf/conf_<component>.proto`（含 `conf_grpc_client.proto` 的 Clients 壳）、`conf.proto` 的 import/字段（含按需创建的 `Data` 消息、`Clients` / `Auth` / `Tracing` 字段）、`config.yaml` 的 data / clients / auth / tracing 段、`internal/data/data.go` / `wire.go` / `main.go` / server 装配缝（`server-params`、`server-providers`、`middleware-*`；MQ 另有 `app-params` / `app-servers` 与只写一次的 `internal/data/rocketmq_handlers.go` 用户桩）、组件声明的 `go.mod` / `mise.toml` 条目、项目级贡献 `deploy/compose/dev/<component>.{yml,env,sh}`、`script/gen.d/<component>.sh`、`script/setup.d/<component>.sh` 与 `gen.files`（如 `buf.gen.client.yaml`、`clients/packages/types/*`） | `app component add` |
| data | `biz/repo.go`、`internal/data/<table>.go`、`internal/data/queries/*.sql`、`internal/data/data.go` 的 ProviderSet 条目、下游 `internal/data/<service>.go` 与 `Data` 的强类型字段、`Clients` 下游 message/字段与 endpoint | `gen data` |
| api 契约 | `api/<app>/v1/*.proto` | `gen proto` |
| api 链路 | `biz/<service>.go`、`service/<service>.go`、`server/*`、`biz/biz.go`、`service/service.go` | `gen api` |
| 元数据 | 项目根 `kratos-kit.toml`（含可选 preset 来源） | kit 唯一写入者 |
| 已安装 skill | `<root>/.claude/`、`<root>/.agents/` 下 kit 清单声明的 skill/command 资产（kit 拥有，不属于消费者文档） | `skills install` 仅更新清单内文件 |

- 文件级归属，不是目录级：`internal/data/data.go` 的骨架归 app new，组件与 data 只改自己的装配项；`internal/data/<resource>.go` 归组件或 data。组件目录拥有组件定义与项目级贡献模板（dev / gen / setup），由组件安装写入 `deploy/compose/dev/`、`script/gen.d/`、`script/setup.d/` 与 `gen.files` 目标；layout 不携带具体服务定义、生成命令或客户端契约包。preset 只选择组件，不重复定义 compose/env/DSN/生成/客户端契约事实。
- 文档归属：受管渲染输出只在项目创建与显式 `docs render` 时由 kit 写入；创建后归消费者所有，可自由编辑。`app new`、`app component add`、`gen data`、`gen proto`、`gen api` **不写、不重新渲染、不检查 `docs/`**。显式 `docs render` 默认不覆盖已存在文件，且不触碰消费者自定义文档与 ADR 正文；`docs render --force` 才覆盖受管渲染输出。
- 文档检查与结构检查分离：`app list --check` 只检查元数据 ↔ 项目结构/组件装配，不检查文档；`docs check --adr` 是独立、显式、只读的 ADR frontmatter 检查，忽略自由格式文档。消费者自写 `docs/**` 不在任何 kit 命令的读取/校验/覆盖范围。
- `go.mod` / `go.sum` 的 toolchain 与项目级 `tool` 指令基线归 layout（随 `project new` 复制）；应用骨架运行库基线 `require` 归 `app new`（缺失才写、已有条目保留）；组件只追加自己声明且缺失的 `require` / `tool` 条目。传递依赖与 direct / indirect 标注由 `go mod tidy` 派生，不算归属；组件不覆盖已有版本。
- `internal/server/*.go` 的骨架归 app new；组件只在 `server-params` / `server-providers` / `middleware-*` 标记处追加，`gen api` 只加 service 注册与构造器参数（参数插在 `server-params` 之前）。
- api 契约与 api 链路都只读 `biz/repo.go` 的接口与结构体；`gen proto` 写 proto，`gen api` 不写 proto；两者都不写 conf/config，不写 `data/`，不写文档。
- data 不写 api 文件；组件已安装 conf/config 的 schema，表模式不再改。下游模式由 gen data 追加 `Clients` 下游 message/字段、endpoint 与强类型 `Data` 字段；`Data` 不使用连接 map。data 不写文档。
- 编译产物（`conf*.pb.go`、`*.pb.go`、`wire_gen.go`）由 `app new`、`gen api`、`app component add`、`gen data` 在 proto、配置或装配缝变化后跑 buf / wire 生成并纳入回滚。`gen proto` 只写 proto 源码，不跑工具；`*.pb.go` 由随后的 `gen api` 生成。
- `biz/repo.go` 每服务一个：`app/<layer>/<svc>/internal/biz/repo.go`；放领域结构体 + Repo 接口。不是 DTO；DTO 转换在 `service`。

## 批量与幂等

- data、proto 与 api 都能批量执行：按表、按 Repo、按 proto service；输出按表名、Repo 名、service 名、方法名排序。
- 只补缺失文件与缺失方法；已有实现不覆盖（`app component add` 的已登记部分缺项状态也只补缺项）。
- `biz/repo.go` 采用追加式生成：只追加缺失的结构体、接口、方法；手写类型可直接写在 `repo.go`，不建 `repo_custom.go`。schema 变更只报告差异，不自动改已有声明。
- service / admin 应用：`app component add postgres sqlc` → `gen data` → `gen proto` → `gen api`；data 先跑，契约其次，链路最后；data 单独可编译，proto 只写源码。
- interface 应用：`app component add grpc-client` → `gen data --downstream`；`Clients` 壳与 endpoint 同源，适配器按 RPC service 命名并各自独占连接，data 单独可编译。
- `app component add` 的四种安装状态见 [component.md](component.md)；重复执行不产生重复文件、字段或 ProviderSet 条目。
- 元数据只在命令成功结束后写入；失败不得留下半登记的 app 或组件。`project new --preset --blueprint` 的多步编排复用各原子命令的快照/回滚/幂等，步骤成功后写元数据，部分失败保留已完成前缀并可 `--resume`（见 [project.md](project.md)）。
- 显式规则包渲染：`project new` 初始创建与 `docs render` 按激活规则集合写入核心规则与激活包；消费者选择/切换 preset 或能力后只有显式 `docs render` 会刷新规则与文档，日常生成命令不触碰。