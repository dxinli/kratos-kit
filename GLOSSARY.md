# GLOSSARY

kratos-kit 的代码生成术语。

## kratos-kit

本仓库实现的代码生成 CLI；负责项目骨架、应用骨架、数据层与 API 层生成。**避免**：代码生成器、generator。

## 数据单元

由一张表或一个下游 RPC 服务生成的一组文件：`biz/repo.go` 中的结构体与接口、`data/<resource>.go`、queries、`data/data.go`、数据相关 conf/config。**避免**：资源单元、模型单元。

## API 单元

由一个 proto service 生成的一组文件：`biz/<service>.go`、`service/<service>.go`、server 注册。**避免**：服务单元（易与领域服务混淆）。

## 应用骨架

`app new` 生成的一个应用单元：`cmd/`、`configs/`、`internal/`、`api/<name>/v1`、`deploy/compose/services/<name>.yml`，以及本单元的编译产物（`conf.pb.go`、`*.pb.go`、`wire_gen.go`）。**避免**：应用单元（与数据/API 单元混淆）。

## 模板契约

kratos-kit 内嵌的、`app new` 渲染应用骨架所用的模板集合与规则：按输出根组织，base 与 layer 叠加。**避免**：模板规范、模板协议。

## 项目骨架

`new` 生成的工程：layout 仓库的 tracked 文件经模块路径、项目名、环境变量前缀改写后的产物；`api/`、`app/`、`deploy/compose/services/` 为空目录。**避免**：模板项目、初始项目、最小 layout。

## layout

`--layout` 指向的输入模板仓库；`new` 只复制其 tracked 文件；不携带应用模板。**避免**：模板项目、骨架。

## Compose 片段

`deploy/compose/services/<name>.yml`；由 `app new` 生成，`new` 不复制，data/api 不修改。

## 叶子文件

数据单元中按表或下游拆分的实现文件，如 `data/<table>.go`、`data/<downstream>.go`。**避免**：adapter（接入层的 adapter 是另一个概念）。

## 领域结构体

`biz/repo.go` 中的领域模型，如 `Store`。不是 DTO。**避免**：model、DTO。

## Repo 接口

`biz/repo.go` 中定义的数据访问接口，由数据单元拥有。**避免**：DAO、repository 包。

## Usecase

`biz/<service>.go` 中的业务用例，由 API 单元拥有。**避免**：service 方法、handler。

## 数据组装

`data/data.go` 的 `NewData`、`Close` 与 `ProviderSet`，以及数据相关的 `conf.proto` / `config.yaml` 字段；归数据单元。**避免**：聚合。

## 数据配置

`conf.proto` 的 `Data` / `Clients` 字段与 `config.yaml` 的 DSN / endpoint；归数据单元。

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

wire 的 provider 集合；数据侧的 `ProviderSet` 在 `data/data.go`，API 侧的在 `biz/biz.go`、`service/service.go`。
