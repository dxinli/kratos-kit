# 能力规则包：interface-client

本文件约束接入层 BFF、grpc-client 组件、强类型下游适配器、OpenAPI/TS 契约与下游错误语义；条目编号稳定。

## 1 BFF 职责与分层

- **IFACE-bff-01**：接入层 `app/interface/<svc>` 只暴露 HTTP，负责端视图、聚合、鉴权前置与下游协议转换；只调用领域服务 gRPC 契约，不直接访问数据库或存储，不复制领域业务规则。
- **IFACE-bff-02**：接入层可以调用多个领域服务（含 `admin`）聚合，但聚合与视图逻辑留在接入层，业务规则与数据权威仍在领域服务。
- **IFACE-data-01**：接入层 `internal/data` 只做下游适配层与装配（包注释、`Data`、`NewData`、`Close`、`ProviderSet`），不承担业务仓储，不放具体查询或下游方法；不引入数据库驱动或 ORM 框架。

## 2 grpc-client 与下游适配器

- **IFACE-client-01**：`grpc-client` 只安装 Clients 壳与接缝：`conf_grpc_client.proto` 的空 `message Clients`、`Bootstrap` 字段 3、`configs/config.yaml` 根级 `clients: {}`（内联空映射，YAML null 会让 required 的 `Clients` 校验失败）、`data.go` 的下游装配参数 `clientsCfg *conf.Clients` 与装配缝、`wire.go` / `main.go` 接线；不装 leaf 文件、不装连接关闭逻辑；`clientsCfg` 的必填由启动校验保证；`Bootstrap` 字段号 1、2 保留给 `server`、`data`。
- **IFACE-client-02**：`Data` 不得用 map 存 gRPC 连接，也不统一关闭；每个下游 RPC service 的强类型字段、适配器、连接与 endpoint 由 `gen data --downstream` 生成；客户端可惰性连接，连通错误在首次使用时暴露。
- **IFACE-client-03**：下游模式先安装 `grpc-client`，再运行 `kratos-kit gen data <app> --downstream <app>.<RpcService>...`；`Clients` 配置按下游应用分组（`clients.<downstream>.endpoint`，endpoint 是应用级），`Data` 字段与适配器按 RPC service 命名；首次生成把 `clients: {}` 展开为块。
- **IFACE-client-04**：下游视图字段类型：标量直传；`google.protobuf.Timestamp` 转为 `*time.Time`；enum 转为 `string`；其他 message 用 `any`（复杂字段手写补齐），保证骨架可编译。
- **IFACE-adapter-01**：接入层 `internal/data` 每个下游 RPC service 一个适配器文件（如 `orders.v1.StoreService` 对应 `store.go`）；适配器实现与 `toBiz<X>` 转换同文件，不拆开；无注解或复杂 RPC 的 TODO 骨架签名与 Repo 接口一致。
- **IFACE-adapter-02**：每个下游适配器独占一条 gRPC 连接（有特殊要求的 app 可使用连接池）；连接由适配器持有与关闭，`Data` 只按依赖顺序组装并统一关闭；新增下游 = 新文件 + `Data` 加字段 + `Close` 加一行。
- **IFACE-adapter-03**：两个下游暴露同名 RPC service 时，文件名升级为 `<downstream>_<service>.go`（如 `orders_store.go`），类型加下游前缀；无冲突保持 `<service>.go`。
- **IFACE-adapter-04**：适配器在装配缝处关闭自己的连接；`Data` 不集中持有连接 map，每个适配器拥有独立连接与关闭责任。
- **IFACE-err-01**：BFF 对下游错误原样透传（reason / code / message 不改写），只有自产拒绝才用接入层错误守卫；下游适配器用 `errors.FromError` 转换错误；传输失败保持 503/504 + 空 reason。

## 3 契约与生成

- **IFACE-contract-01**：客户端类型只从 `clients/packages/types` 取，禁止各端手抄；共享 TS 与 OpenAPI 由 `buf.gen.client.yaml` 生成到 `clients/packages/types/src/gen` 与 `docs/openapi/openapi.yaml`，只暴露接入层契约，生成物入库且禁止手改。
- **IFACE-contract-02**：interface 的 proto 手写，不经 `gen proto`；`google.api.http` 只在接入层 proto，公开 OpenAPI 只由接入层生成。
- **IFACE-test-01**：下游适配器按 RPC service 命名、同名升级、`Data` 无连接 map、惰性连接与 BFF 错误透传有单元测试覆盖；`gen data --downstream` 失败回滚 app 目录快照。
