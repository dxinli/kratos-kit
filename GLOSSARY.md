# GLOSSARY

kratos-kit 的代码生成与文档术语。术语用于规格、规则与代码注释；同一概念不另造同义词。

## kratos-kit

本仓库实现的代码生成 CLI；负责项目骨架、应用骨架、数据层与 API 层生成。**避免**：代码生成器、generator。

## 数据单元

由 `gen data` 从一张表或一个下游 RPC 服务生成的一组文件：`biz/repo.go` 中的结构体与接口、`internal/data/<resource>.go`、queries、`internal/data/data.go` 的 ProviderSet 条目；数据相关 conf/config 由**组件**安装。**避免**：资源单元、模型单元。

## API 单元

由一个 proto service 生成的一组文件：`biz/<service>.go`、`service/<service>.go`、server 注册。**避免**：服务单元（易与领域服务混淆）。

## 应用骨架

`app new` 生成的一个应用单元核心：`cmd/`、`configs/`（仅 server）、`internal/`（含最小 `data.go` 装配缝）、`api/<name>/v1`、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile`、**元数据**条目，以及本单元的编译产物（`conf.pb.go`、`*.pb.go`、`wire_gen.go`）。不含 Data 消息、Data/DB 配置字段、sqlc、migrations；这些由**组件**安装。**避免**：应用单元（与数据/API 单元混淆）。

## 应用单元

`app/<layer>/<name>` 下的一个应用目录；**应用骨架**是它的初始形态，组件安装与 data/api 生成围绕它展开。**避免**：应用骨架、服务单元。

## 应用层（layer）

Kratos 的应用类型分类：`interface`、`service`、`admin`、`job`、`task`。决定应用目录 `app/<layer>/<name>`、应用模板叠加与组件 `layers` 限制，也是**元数据**的 `layer` 字段取值；当前 `app new` 支持 `service`（`--service`）、`admin`（`--admin`）与 `interface`（`--interface`）。`admin` 复用 `service` 模板，除输出目录 `app/admin/<name>` 与元数据 `layer = "admin"` 外，端口、组件与生成流程与 `service` 完全一致。**避免**：代码分层。

## 模板契约

kratos-kit 内嵌的模板集合与规则：`app new` 的应用模板按输出根组织，base 与 layer 叠加；**组件目录**按组件提供文件、配置 proto message 与**装配缝**片段。项目不携带、不覆盖模板；外部组件协议保留但 v1 不启用。**避免**：模板规范、模板协议。

## 组件

可添加到应用的结构化集成单元：Kratos contrib 模块（registry、config、tracing、metrics、认证、编码、可观测性）与基础设施集成（postgres、redis、rocketmq、sqlc、下游 gRPC client、logging、tracing、auth）。由模板与清单定义，可携带 Go 依赖、工具、代码、conf/config 与部署片段；组件内部可声明生成能力（如 sqlc、ent），由 `gen data` 分派。用户只看到一层组件。**避免**：中间件、插件。

## 数据组件

声明数据能力并向应用装配 `Data` 的组件；v1 为 `postgres`、`redis`、`rocketmq`。与声明数据生成能力的**数据后端**（如 `sqlc`、`ent`）区分。**避免**：数据后端、数据库驱动。

## 工具声明

**组件**对所需工具及版本的声明：Go 工具并入其所属 Go module 的版本约束，项目以 `go.mod` 的 `require` 与 `tool` 指令安装并用 `go tool` 调用；非 Go 工具按带后端限定的 mise 工具 key 安装。layout 不携带组件所需的工具。版本以 `go.mod` / `mise.toml` 为准。**避免**：工具依赖、插件依赖。

## 项目基线依赖

layout 的 `go.mod` 为项目固定 Go 版本与 toolchain、项目级 `tool` 指令及其版本，随 `project new` 复制；**应用骨架**与生成代码直接需要的运行库基线（Kratos v3、grpc、protobuf、protovalidate 等）由 `app new` 在生成时补写进项目 `go.mod`，已有条目保留版本。**组件**声明的依赖由 `app component add` 写入；传递依赖由 `go mod tidy` 维护，不属于基线声明。**避免**：全局依赖、layout 依赖、传递依赖清单。

## 组件目录

kratos-kit 内置的组件定义集合；项目不携带、不覆盖。每个组件含清单、模板、装配缝声明与可选的生成能力（如 sqlc、ent）。**避免**：插件市场、模板目录。

## 数据后端

**组件**声明的数据生成能力，如 sqlc、ent；`gen data` 按当前应用安装的唯一数据后端分派。**避免**：ORM、代码生成器。

## 数据组件启动契约

**组件**（postgres、redis、rocketmq 等）共用的配置与装配规则：必填配置在启动校验中失败，组件构造函数只返回可用句柄或 error，不用 nil 或空配置表示禁用。**避免**：nil 池、typed-nil、空配置禁用。

## MQ 组件

按 broker 拆分的数据组件（v1 为 `rocketmq`，允许 `service` / `admin`）：安装生产者/消费者连接、消费者生命周期与订阅注册、**消息信封**编解码；不含 outbox 与事件契约生成。**避免**：消息中间件插件、broker 抽象层。

## 消息信封

MQ 组件放在消息体中的 JSON 结构：`id`、`type`、`version`、`occurred_at`、`request_id`、`trace_id`、`content_type`、`payload`；`payload` 在 JSON 中始终是负载字节的 base64 字符串，`content_type` 说明 base64 解码后的字节如何解释：默认 `application/protobuf` 为 protobuf 二进制，也支持 `application/json` 的 protojson 字节。**避免**：消息头、包装器。

## 外部组件

通过 kit 的组件协议从外部 source 提供、而非内嵌在**组件目录**中的组件；v1 保留协议但不启用安装。**避免**：插件、第三方模板。

## 中间件

Kratos transport middleware，如 `recovery`、`validation`、tracing、metrics、logging、auth；由核心骨架或**组件**安装，本身不是组件。核心固定 `recovery` / `validation`；组件中间件按骨架预留的固定槽位插入：`middleware-tracing` → `middleware-logging` → `middleware-auth`，顺序不随安装先后变化。**避免**：组件。

## 元数据

项目根 `kratos-kit.toml` 的结构化登记表：记录项目（layout、ref、commit，以及可选的 preset 来源）与应用（name、layer、port、image、components）；组件以表数组记录名字与来源。由 kratos-kit 写入，供工具、人与 agent 读取。**避免**：项目配置、manifest。

## 装配缝

应用骨架文件中用 `kratos-kit:` 注释标记出的插入点：`providers`、`data-fields`、`data-params`、`data-init`、`data-close`、`wire-params`、`composition-root`、`app-params`、`app-servers`、`conf-imports`、`conf-fields`、`conf-messages`、`conf-helpers`、`bootstrap-data`、`bootstrap-fields`、`clients-fields`、`data-downstreams`、`config-data`、`server-providers`、`server-params`、`middleware-tracing`、`middleware-logging`、`middleware-auth`；**组件**只允许在标记处追加，标记之外不改。`app-params` 位于 service / admin `cmd/main.go` 的 `newApp` 参数列表，`app-servers` 位于其 `kratos.Server(...)` 调用内，用于挂入需要进程生命周期的组件传输（如 MQ 消费者）。seam 可带 `layers` 只安装到指定层（空表示组件允许的所有层）。所有标记都是**插入**语义：标记位于它扩展的构造内部（结构体、参数列表、`wire.NewSet`、`wireApp` 调用、中间件链、YAML 根键），片段行插在标记行之后。`config-data` 在根键不存在时创建根键与根内标记（`data:` 默认；`// kratos-kit:config-data-root <key>` 选择 `clients` 等根）；片段没有字段行时根键写成内联空映射 `clients: {}  # kratos-kit:config-data`，有字段行时写成块并逐行插入；后续片段把内联 `{}` 展开成块。已有根键但无标记视为手改、报错（旧项目豁免）。`bootstrap-data` 把共享的 `Data data = 2 [(buf.validate.field).required = true]` 字段插进 `Bootstrap`（首个数据组件安装时写入，后续数据组件幂等跳过；旧应用里的无校验字段由写入器原地改写成 required，不追加第二个字段），配置缺项由 protovalidate 在启动校验时报错，生成代码不手写 nil 校验，`conf-messages` 是共享消息的插入点（首个数据组件在此创建 `Data` 消息与 `conf-fields` 标记），`bootstrap-fields` 把组件自己的字段插进 `Bootstrap`，`data-downstreams` 标记留在 `Data` 结构体内供 `gen data --downstream` 追加适配器字段，`config-data-root` 是片段指令而非标记。片段可用 `// kratos-kit:import <path>` 行声明 Go 导入，由写入器并入目标导入块。幂等规则：片段的每个非指令、非空行都已出现（空白归一化）即视为已应用，不重复写入；重跑与 `gen data` 之后的状态不漂移，手改文件不被覆盖。**旧项目**（v1，无任何标记）的 `--adopt` 只登记已有安装：无标记的装配缝一律跳过，不补文件、不改 conf/config，`app list --check` 同样豁免其组件文件/装配缝检查。**避免**：扩展点、hook。

## 安装状态

`app component add` 的四种状态：已登记且齐全（幂等空操作）、已登记但部分缺项（只补缺项）、未登记且无文件（全新安装）、未登记但已有文件（报错，需 `--adopt` 登记）。**避免**：重复安装、覆盖安装。

## 幂等

重复执行同一命令后，文件、字段、ProviderSet 条目与元数据保持等价，不产生重复写入或覆盖已有手写实现。**避免**：缓存、重试。

## 项目骨架

`project new` 生成的工程：layout 仓库的 tracked 文件经模块路径、项目名、环境变量前缀改写后的产物；`api/`、`app/` 含 README 目录说明，`deploy/compose/services/` 为空目录；写项目**元数据**。**避免**：模板项目、初始项目、最小 layout。

## 项目模板

`layout/` 中由 `project new` 复制并改写的工程骨架源，包括根 `Makefile`、脚本、buf 配置、CI、核心文档/核心规则源与 `api/`、`app/` 目录说明；应用骨架、占位契约、组件目录、preset 与能力规则包由 kratos-kit 另行提供，不属于项目模板。消费者项目中的文档是渲染后的完成态消费者文档。**避免**：应用模板、组件目录。

## layout

`--layout` 指向的输入模板仓库；`project new` 只复制其 tracked 文件并保留项目骨架与核心文档/核心规则；不携带应用模板、**组件**工具、preset 或能力规则包源。缺省使用随 kratos-kit 发布的内建 layout；显式给出外部 `--layout` 时覆盖内建。**避免**：模板项目、骨架。

## 内建 layout

随 kratos-kit 发布的内置 layout（仓库根 `layout/`），在 `project new` / `project init` 未指定外部 `--layout` 时作为项目骨架与核心文档/规则源；元数据记为 `layout = "builtin"`。**避免**：默认模板、内置模板。

## preset / 预设

kit 侧可复用的声明式组合输入：按应用层声明默认组件与端口、可选预设应用、策略默认值、额外能力规则包与文档模板引用；内建 `default` / `minimal` 或外部本地路径 / git URL。属于生产输入，不复制进消费者项目。**避免**：模板、脚手架模式。

## blueprint / 蓝图

消费者拥有的结构化项目声明 `blueprint.toml`：preset 引用、应用清单（层、端口、组件、依赖、职责、ADR 引用）、前端、外部系统、数据所有权与策略覆盖；kit 只读取与校验，不生成、不修改。**避免**：项目配置、manifest。

## 核心规则

始终生效的通用约束：`docs/agents/rules/coding.md`、`engineering.md`、`adr.md`；与具体组件、preset、应用层无关，不写条件句。**避免**：通用规则、基础规则。

## 能力规则包

按已安装组件、应用层或 preset 显式激活的规则集合（`service-data`、`messaging`、`interface-client`、`api-policies`）；源在 kit 侧，激活后渲染为 `docs/agents/rules/packs/<pack>.md`，规则 ID 带稳定前缀。**避免**：规则模板、规则插件。

## 激活规则包

当前项目中由已安装组件、应用层与 preset `extra_packs` 激活的能力规则包集合；只有激活的包写入消费者项目并被 `AGENTS.md` 路由。**避免**：已安装规则、规则子集。

## 消费者文档

生成到消费者项目中、创建后归消费者所有的文档：受管渲染输出（架构/项目管理 spec、README、核心规则、激活规则包、ADR 说明/模板、AGENTS 路由等）以及消费者自写的 spec 与 ADR；kit 仅在 `project new` 初始创建与显式 `docs render` 写入，默认不覆盖。**避免**：项目模板、kit 文档。

## Compose 片段

`deploy/compose/services/<name>.yml`；由 `app new` 生成，含镜像、端口、healthcheck 与 `build:`；`project new` 不复制，data/api 不修改。

## 叶子文件

数据单元中按表、下游 service 或组件拆分的实现文件，如 `internal/data/<table>.go`、`internal/data/<service>.go`、`internal/data/<component>.go`（表实现与 data.go 同包，wire 的 ProviderSet 同包引用）。**避免**：adapter（接入层的 adapter 是另一个概念）。

## 领域结构体

`biz/repo.go` 中的领域模型，如 `Store`。不是 DTO。**避免**：model、DTO。

## Repo 接口

`biz/repo.go` 中定义的数据访问接口，由数据单元拥有。**避免**：DAO、repository 包。

## Usecase

`biz/<service>.go` 中的业务用例，由 API 单元拥有。**避免**：service 方法、handler。

## 下游适配器

接入层 `internal/data` 中按下游 RPC service 拆分的文件与类型，如 `fulfillment.StoreService` → `store.go` / `storeRepo` / `store`；一个适配器独占一条 gRPC 连接，`Data` 只做组装与关闭。由 `gen data --downstream` 生成；两个下游应用有同名 service 时升级为 `<downstream>_<service>`。**避免**：client pool、连接 map。

## 数据组装

`internal/data/data.go` 的 `Data`、`NewData`、`Close` 与 `ProviderSet`；骨架与装配缝归 app new，**组件**装壳与装配项（数据组件加连接，grpc-client 加 `Clients` 壳与参数），`gen data` 加仓储实现与下游强类型字段/适配器条目。数据相关的 `conf.proto` / `config.yaml` 字段由组件拥有。**避免**：聚合。

## 数据配置

`conf.proto` 的 `Data` / `Clients` 与 `config.yaml` 的 DSN / endpoint；`Data` 消息由首个数据组件按需创建，`Clients` 壳由 grpc-client 安装，下游 message/字段与 endpoint 由 `gen data --downstream` 追加；表模式不改。

## API 契约

`api/<app>/v1/*.proto` 中的 service / message / rpc：API 对外的接口定义。标准 CRUD 部分由 `gen proto` 生成，其余手写；是 `gen api` 的唯一输入。**避免**：模板 proto、DTO。

## API 组装

Usecase/service 注册、`biz/biz.go`、`service/service.go`；归 API 单元。

## 业务聚合

BFF usecase 组合多个下游；手写，不是生成器的组装。**避免**：组装。

## 注解

proto RPC 上的 `// repo: Interface.Method` 注释，把端点映射到 Repo 方法。

## 生成链路

service 转换 → usecase → Repo 接口调用；止于 Repo 接口，不含 data 实现。

## 复杂业务

没有 `// repo:` 注解的 RPC；生成器只出 TODO 骨架，逻辑手写。**避免**：非 CRUD。

## 标准 CRUD proto

`gen proto <app> --all` 为 service / admin 应用中没有对应 proto service 的 Repo 自动生成的契约：端点按 API 规范命名，带 `// repo:` 注解；按 proto service 判定是否已存在，create-only，已有 proto 不改写。**避免**：模板 proto。

## 批量

`gen data <app> --all` / `gen proto <app> --all` / `gen api <app> --all`；分别按表、按 Repo、按 proto service 执行。

## 追加式生成

只追加缺失的结构体、接口、方法；不覆盖已有声明。`biz/repo.go` 使用该策略。

## sqlc 模型

sqlc 从 migrations 生成的 `models.go`；提供表、列、Go 类型与可空标量，作为 data 的 schema 读取结果。不是 schema 源。

## 主键约定

主键为 `id` 或 `<单数表名>_id`；整数 identity 与 uuid 用 DB 默认，text 由调用方提供。

## 占位契约

`app new` 生成的 `Ping` proto，用于验证五层链路。

## 端点

proto RPC 名，按 API 规范命名；可与 Repo 方法名不同。

## DTO

传输结构；转换在 `service`，不放在 `biz`。

## ProviderSet

wire 的 provider 集合；数据侧的 `ProviderSet` 在 `internal/data/data.go`，由骨架、组件与 `gen data` 共同登记条目；API 侧的在 `biz/biz.go`、`service/service.go`。
