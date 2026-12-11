# GLOSSARY

kratos-kit 的代码生成术语。

## kratos-kit

本仓库实现的代码生成 CLI；负责项目骨架、应用骨架、数据层与 API 层生成。**避免**：代码生成器、generator。

## 数据单元

由 `gen data` 从一张表或一个下游 RPC 服务生成的一组文件：`biz/repo.go` 中的结构体与接口、`data/<resource>.go`、queries、`data/data.go` 的 ProviderSet 条目；数据相关 conf/config 由**组件**安装。**避免**：资源单元、模型单元。

## API 单元

由一个 proto service 生成的一组文件：`biz/<service>.go`、`service/<service>.go`、server 注册。**避免**：服务单元（易与领域服务混淆）。

## 应用骨架

`app new` 生成的一个应用单元核心：`cmd/`、`configs/`（仅 server）、`internal/`（含最小 `data.go` 装配缝）、`api/<name>/v1`、`deploy/compose/services/<name>.yml`、`deploy/docker/<name>.Dockerfile`、**元数据**条目，以及本单元的编译产物（`conf.pb.go`、`*.pb.go`、`wire_gen.go`）。不含 Data/DB 配置字段、sqlc、migrations；这些由**组件**安装。**避免**：应用单元（与数据/API 单元混淆）。

## 模板契约

kratos-kit 内嵌的模板集合与规则：`app new` 的应用模板按输出根组织，base 与 layer 叠加；**组件目录**按组件提供文件、配置 proto message 与**装配缝**片段。项目不携带、不覆盖模板；外部组件协议保留但 v1 不启用。**避免**：模板规范、模板协议。

## 组件

可添加到应用的结构化集成单元：Kratos contrib 模块（registry、config、tracing、metrics、认证、编码、可观测性）与基础设施集成（postgres、redis、sqlc、下游 gRPC client）。由模板与清单定义，可携带 Go 依赖、代码、conf/config 与部署片段；组件内部可声明生成能力（如 sqlc、ent），由 `gen data` 分派。用户只看到一层组件。**避免**：中间件、插件。

## 组件目录

kratos-kit 内置的组件定义集合；项目不携带、不覆盖。每个组件含清单、模板、装配缝声明与可选的生成能力（如 sqlc、ent）。**避免**：插件市场、模板目录。

## 数据后端

**组件**声明的数据生成能力，如 sqlc、ent；`gen data` 按当前应用安装的唯一数据后端分派。**避免**：ORM、代码生成器。

## 外部组件

通过 kit 的组件协议从外部 source 提供、而非内嵌在**组件目录**中的组件；v1 保留协议但不启用安装。**避免**：插件、第三方模板。

## 中间件

Kratos transport middleware，如 `recovery`、`validation`、tracing、metrics；由核心骨架或**组件**安装，本身不是组件。**避免**：组件。

## 元数据

项目根 `kratos-kit.toml` 的结构化登记表：记录项目（layout、ref、commit）与应用（name、layer、port、image、components）；组件以表数组记录名字与来源。由 kratos-kit 写入，供工具、人与 agent 读取。**避免**：项目配置、manifest。

## 装配缝

应用骨架文件中用 `kratos-kit:` 注释标记出的插入点（如 providers、data-fields、conf-imports、conf-fields、clients-fields、config-data）；**组件**只允许在标记处追加，标记之外不改。写入语义：`data-fields` / `data-params` / `data-close` / `providers` 的片段是整段声明的**替换**（片段自带完整声明）；`data-init` / `conf-imports` / `conf-fields` 在标记后**插入**；`wire-params` 只换签名；`composition-root`（`cmd/main.go`）换 wireApp 调用行；`config-data` 在 config.yaml 无标记时创建 `data:` 根键。片段可用 `// kratos-kit:import <path>` 行声明 Go 导入，由写入器并入目标导入块。已应用的片段不重复写入（幂等），手改文件不被覆盖。**旧项目**（v1，无任何标记）的 `--adopt` 只登记已有安装：无标记的装配缝一律跳过，不补文件、不改 conf/config，`app list --check` 同样豁免其组件文件/装配缝检查。**避免**：扩展点、hook。

## 项目骨架

`new` 生成的工程：layout 仓库的 tracked 文件经模块路径、项目名、环境变量前缀改写后的产物；`api/`、`app/`、`deploy/compose/services/` 为空目录；写项目**元数据**。**避免**：模板项目、初始项目、最小 layout。

## layout

`--layout` 指向的输入模板仓库；`new` 只复制其 tracked 文件；不携带应用模板。**避免**：模板项目、骨架。

## Compose 片段

`deploy/compose/services/<name>.yml`；由 `app new` 生成，含镜像、端口、healthcheck 与 `build:`；`new` 不复制，data/api 不修改。

## 叶子文件

数据单元中按表、下游或组件拆分的实现文件，如 `internal/data/<table>.go`、`data/<downstream>.go`、`data/<component>.go`（表实现与 data.go 同包，wire 的 ProviderSet 同包引用）。**避免**：adapter（接入层的 adapter 是另一个概念）。

## 领域结构体

`biz/repo.go` 中的领域模型，如 `Store`。不是 DTO。**避免**：model、DTO。

## Repo 接口

`biz/repo.go` 中定义的数据访问接口，由数据单元拥有。**避免**：DAO、repository 包。

## Usecase

`biz/<service>.go` 中的业务用例，由 API 单元拥有。**避免**：service 方法、handler。

## 数据组装

`data/data.go` 的 `Data`、`NewData`、`Close` 与 `ProviderSet`；骨架与装配缝归 app new，**组件**加连接与装配项，`gen data` 加仓储实现条目。数据相关的 `conf.proto` / `config.yaml` 字段由组件拥有。**避免**：聚合。

## 数据配置

`conf.proto` 的 `Data` / `Clients` 字段与 `config.yaml` 的 DSN / endpoint；由**组件**安装，`gen data` 表模式不改；`Clients` 的下游 message/字段由 `gen data --downstream` 追加。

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

`gen api <app> --all` 为 service app 中没有 proto 的 Repo 自动生成的契约：端点按 API 规范命名，带 `// repo:` 注解。**避免**：模板 proto。

## 批量

`gen data <app> --all` / `gen api <app> --all`；按表或按 service 执行。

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

wire 的 provider 集合；数据侧的 `ProviderSet` 在 `data/data.go`，由骨架、组件与 `gen data` 共同登记条目；API 侧的在 `biz/biz.go`、`service/service.go`。
