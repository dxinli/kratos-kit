# 项目元数据与组件模型

## Update 2026-12-18

应用层新增 `admin`：`project init` 同时扫描 `app/admin/*`，元数据 `layer` 允许 `service` / `admin` / `interface`；`app new --admin` 写入 `layer = "admin"`，端口与 `service` 相同（gRPC 默认 9000）。组件清单的 `layers` 词汇增加 `admin`：原仅允许 `service` 的组件（postgres、sqlc、rocketmq）改为允许 `service` 与 `admin`，原 service/interface 两层组件（redis、logging、tracing、auth）增加 `admin`；`grpc-client` 仍只允许 `interface`。下文命令示例中的 `--service|--interface` 与扫描列表、组件表以下述为准。

## Update 2026-12-14

标准 CRUD proto 的生成从 `gen api --all` 拆到独立的 `gen proto`：`gen proto` 只读 `biz/repo.go`、只写 `api/<app>/v1/*.proto`，不跑工具；`gen api` 只消费 proto 生成链路。下文“简单 CRUD proto 由 `gen api <app> --all` 生成”的表述由 ADR-0007 取代，文件归属与流水线顺序以 ADR-0007 与 `docs/REQUIREMENTS.md` §3.8/3.9 为准。

## Update 2026-12-13

`app new` 不再生成空 `message Data`；`Data` 消息与 `Bootstrap.data` 由首个数据组件按需创建（ADR-0004）。`grpc-client` 保留为组件，但只安装 `Clients` 壳、`clients:` 根与装配缝；强类型下游字段、适配器与 endpoint 归 `gen data --downstream`，适配器按 RPC service 命名，不再使用连接 map（ADR-0005）。下文关于“两层都保留 `Data data = 2`”以及 `Clients` 由 grpc-client 与 gen data 双重拥有的表述，以本节为准。

kratos-kit 在项目根维护 `kratos-kit.toml` 作为唯一登记表，记录 layout 来源与每个应用的 name / layer / port / image / components；kit 是唯一写入者，人与 agent 只读。应用骨架收缩为五层 Ping 核心，数据库、sqlc、Redis、下游 client 等由 `app component add` 以组件形式安装；组件目录内嵌在 kit，项目不覆盖、不携带模板。组件只能通过 `kratos-kit:` 装配缝修改共享文件；配置 proto 采用每组件一个 `conf_<component>.proto`，由 kit 生成文件头并维护 import 与字段行。`gen data` 按声明了数据生成能力的组件分派后端。外部组件协议保留，v1 不启用；启用需同时满足受信来源、钉死 commit、staging diff + 显式 apply、禁止 hooks 与外部生成器。

## 元数据

`kratos-kit.toml` 放在项目根，TOML，顶层 `schema = 1`。权威性是“登记表”：kit 写，人/agent 读；手工编辑不受支持，下一次 kit 写入会规范化为 kit 生成的形式，读命令会校验并报错而不是猜测。

记录字段：

```toml
schema = 1

[project]
name = "xianke"
layout = "../xianke/layout"   # 本地路径相对项目根；git URL 原样
# ref = "main"                # 仅 git URL
# commit = "..."              # 仅 git URL，解析后记录

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "layout/fulfillment"

[[app.component]]
name = "postgres"
source = "embedded"
```

- `module` 不记录，`go.mod` 是权威；`env_prefix` 不记录，由 name 派生。
- 不写时间戳，保证 golden 与 `--check` 稳定。
- `components` 是表数组；v1 只写 `source = "embedded"`，为将来外部组件保留 `source` / `ref` / `commit`。
- 不记录组件版本与依赖版本；版本以 `go.mod` / `mise.toml` 为准。
- 不单独记录中间件：`recovery` / `validation` 是核心固定项，其他中间件由组件代表。

写入时机：`project new` 成功后写项目元数据；`app new` / `app component add` 成功后追加或更新；失败回滚，元数据最后写。`project new` 排除 layout 自带的 `kratos-kit.toml`，始终写自己的一份。

`project init` 扫描 `go.mod`、`app/service/*`、`app/interface/*` 与 `configs/config.yaml` 写出元数据；`--layout` 可选，组件先留空，之后用 `app component add --adopt` 登记已有安装。

除 `project new` 与 `project init` 外，读写 app 的命令（`app new`、`app list`、`app component`、`gen data`、`gen api`）在元数据缺失时报错并提示先运行 `project init`；这些命令不自动创建元数据。

## 命令面

```text
kratos-kit project new <dir> --layout <path|url> [--ref <ref>] --module <path> ...
kratos-kit project init [--layout <path|url>] [--ref <ref>]
kratos-kit app new <name> --service|--interface ...
kratos-kit app list [--json] [--check]
kratos-kit app component list [<app>] [--json]
kratos-kit app component add <app> <component>... [--adopt] [--dry-run|--check]
```

`app component add` 的位置参数是应用名 + 一个或多个组件；依赖按 DAG 自动解析（`sqlc → postgres`），按顺序安装。`app component list` 无 app 时列可用组件，有 app 时列已安装组件。`app list --check` 只检查登记表 ↔ 文件系统的结构一致性：app 目录缺失、目录未登记、组件文件或装配缝缺失、引用了不存在的组件；不比较 port / image 与生成配置的值。

## 组件模型

用户只看到一层“组件”；组件内部可以声明数据生成能力（`generator = "data"`），供 `gen data` 分派。v1 实现：

| 组件 | 类别 | 层 | requires | 生成能力 |
| --- | --- | --- | --- | --- |
| postgres | data | service | — | — |
| sqlc | codegen | service | postgres | data |
| redis | data | service/interface | — | — |
| grpc-client | client | interface | — | — |

Kratos contrib（registry、config、tracing、metrics、auth 等）后续按同一机制加入。新数据后端（如 ent）需要随 kratos-kit 发布新的组件与生成实现；模板本身不承担生成逻辑。

`app new` 不再生成 `Data` / `Database` 配置字段、pgx 数据层、`migrations/`、`sqlc.yaml` 或 `queries/`；它生成最小的 `internal/data/data.go` 装配缝（`Data`、`NewData`、`Close`、`ProviderSet`），由组件往里加叶子文件与装配项。

组件安装只允许修改声明过的装配缝：

- `internal/data/data.go`：providers、Data 字段、NewData 参数、初始化与关闭。
- `internal/conf/conf.proto`：`conf-imports`、`conf-fields` 两个标记；`Data` 消息永远留在共享文件里，组件字段行插入其中。
- `configs/config.yaml`：`config-data` 标记。
- `internal/conf/conf_grpc_client.proto`：`clients-fields` 标记，`gen data --downstream` 在此追加强类型下游 message 与字段。
- `cmd/wire.go` / `cmd/main.go`：wire 参数与组合根。
- `server/grpc.go` / `http.go`：中间件链。
- `go.mod` / `mise.toml`：结构化依赖与工具条目。

标记之外的文件内容不由组件修改；删除组件时 kit 同时撤销叶子文件、import、字段与装配项。

## 配置 proto

采用每组件一个 `conf_<component>.proto`：

- 组件只提供 message 体；kit 生成 `syntax` / `package` / `go_package` 文件头，并渲染组件声明的 imports。
- 共享 `conf.proto` 保留 `Bootstrap`、`Server`、`Data`；kit 在 `conf-imports` 处加 import，在 `conf-fields` 处加字段行。两层都保留 `Data data = 2`；interface 的 `Clients` 由 grpc-client 作为 `Bootstrap` 字段 3 添加，config 仍是根级 `clients:`。
- 组件清单为插入字段声明固定字段号；`Bootstrap` 的 1、2 保留给 `server`、`data`，组件字段从 3 起。kit 在加载组件目录时校验同一消息内字段号不重复。
- 选 B 而不是单文件 snippet 的原因：组件作者要能 fork 后独立提供配置文件；kit 吸收 import、`go_package`、字段号一致性的复杂度。代价是合并引擎要保证文件、import、字段三者一致，回滚要同时撤销三者。调研见 `docs/research/q27-component-conf-protos.md`。
- 迁移到 B 是记录在案的决定；若从 A 迁到 B，在 layout 的 `FILE` breaking 集合下会表现为 `FILE_NO_DELETE`，因此 v1 直接落 B。

## 数据后端与生成边界

`gen data` 要求已安装一个声明 `generator = "data"` 的组件；v1 是 sqlc，ent 后续作为第二个后端。找不到或找到多个都报错。表模式只生成 `biz/repo.go`、`data/<table>.go` 与 queries，不修改 conf/config；下游模式要求 `grpc-client`，按 layout 的强类型 `Clients` 形状增加字段与 config，并跑 buf。

简单 CRUD proto 由 `gen api <app> --all` 生成：先为 `biz/repo.go` 中没有对应 proto 的 Repo 生成标准 CRUD proto，再处理全部 proto；`--proto` 只处理指定文件，不生成新 proto。

编译产物不再固定归 `app new`：任何修改 proto 或装配缝的命令（`app component add`、`gen data` 下游模式、`gen api --all`）都负责跑 buf / wire、更新 `*.pb.go` 与 `wire_gen.go`，并纳入回滚。app new 只负责初始产物。

## 版本、安装状态与回滚

依赖版本策略：`go.mod` / `mise.toml` 已有条目原样保留，kit 不覆盖、不升级；缺失时写入组件目录的默认版本；低于组件声明的 `min_version` 时报错并给出升级命令。组件版本不写进元数据。

安装状态：

1. 元数据有、文件与装配缝齐全：幂等空操作。
2. 元数据有、部分缺失：只补缺失项，不覆盖已存在文件。
3. 元数据无、组件文件不存在：正常安装。
4. 元数据无、但组件文件已存在：报错；`--adopt` 只登记并补装配缝，不重写叶子文件。

失败回滚：全部模板先在内存渲染；记录将创建/修改的文件快照；写盘后跑 buf / wire / go mod tidy / go build；任一步失败恢复快照并删除新建文件；外部下载与模块缓存不回滚并报告。元数据最后写，写入失败同样回滚。

## Dockerfile

`app new` 生成 `deploy/docker/<name>.Dockerfile`，构建上下文为项目根；Compose 片段增加：

```yaml
build:
  context: ../../..
  dockerfile: deploy/docker/<name>.Dockerfile
```

多阶段构建：`golang:<go.mod 的 go 版本>` 构建，`CGO_ENABLED=0 go build -trimpath -ldflags "-s -w"`；运行阶段 `alpine:3.20` + `ca-certificates`，service 放 `grpc-health-probe`，interface 装 `curl`，非 root，`EXPOSE` 端口。这样与现有 Compose healthcheck 对齐；后续换 distroless 需同步改 healthcheck。

## 外部组件

v1 不启用外部组件安装：不暴露 `--from`，只读内置组件目录。`component.toml` 的 `schema`、`source` / `ref` / `commit` 元数据字段、seam 协议先在文档与 ADR 里定好，启用时是增量。

未来启用门槛（全部满足）：

1. 受信来源：allowlist，或签名 commit/tag + 钉死 commit。
2. 安装到 staging，强制 diff 审查，显式 `--apply` 才写项目。
3. 禁止 hooks 与外部生成器；只允许清单、模板、依赖与装配缝声明。
4. 路径逃逸校验：只允许 app 目录、`deploy/docker/<app>.Dockerfile`、`deploy/compose/services/<app>.yml` 与声明的 modules/tools 结构化修改。

沙箱/签名只解决“来源与安装进程隔离”，不能证明生成的 Go 代码安全；真正的闸门是 allowlist + diff 审查 + 代码 review。外部组件本质上是往项目里贡献代码，不能当成运行时插件。

## Considered Options

- **元数据作为派生索引**：文件系统与代码是权威，kit 每次重建元数据；避免登记表漂移，但 layout 来源、组件列表、端口意图无法可靠反推，agent 也读不到稳定清单。
- **人/agent 可编辑元数据**：更像声明式配置，但生成器需要处理“声明与代码不一致”的合并语义；v1 不做。
- **项目级模板覆盖（`.kratos-kit/components/`）**：方便单项目定制，但用户必须理解模板；与“组件只随 kit 发布”冲突，v1 取消。
- **组件分用户可见的两层（模板组件 / 数据后端）**：实现上需要区分，但用户概念上只应看到一层组件。
- **配置 proto 单文件 snippet（A）**：kit 最简，但组件配置不是独立文件；fork 加组件时作者要提供插入片段。
- **配置 proto 每组件文件（B）**：组件文件独立，kit 承担 import / `go_package` / 字段一致性。
- **外部组件直接启用**：方便第三方生态，但沙箱与签名不足以证明生成代码安全；v1 只保留协议。

## Consequences

- 现有 v1 项目需要 `project init` 写元数据，并用 `app component add --adopt` 登记已有数据库/sqlc 集成；首次迁移需要人工确认。
- `app new` 生成物变小；数据库、sqlc、Redis、下游 client 都是显式步骤。
- 组件作者新增组件时需要同时提供清单、模板、proto message 与装配缝声明；kit 负责渲染、字段号、import、回滚。
- 编译产物由最后修改契约/装配缝的命令再生；`--check` 需要能发现 stale `conf.pb.go`。
- 外部组件启用被推迟；在满足门槛前，第三方能力通过 fork 加组件或并入 kit 发布。
</content>
