# grpc-client 只装 Clients 壳，下游强类型装配归 gen data

`grpc-client` 保留为可安装组件，但职责收缩为“壳 + 接缝”：安装 `conf_grpc_client.proto` 的空 `message Clients`（带 `// kratos-kit:clients-fields`）、`Bootstrap` 字段 3、`clients:` 根键、`data.go` 的 `// kratos-kit:data-downstreams` 标记、`clientsCfg *conf.Clients` 参数（nil 由 protovalidate 的 `required` 排除，装配代码不手写校验），以及 `wire.go` / `main.go` 的接线。它不再在 `Data` 里放 `clients map[string]*grpc.ClientConn`，也不统一关闭连接。每个下游 RPC service 的强类型字段、适配器、连接与关闭由 `gen data --downstream` 生成：适配器按 RPC service 命名（`StoreService` → `store.go` / `storeRepo` / `store` / `newStoreRepo` / `NewStoreRepo`），每个适配器独占自己的 `v1.<Service>Client` 与 `*grpc.ClientConn`；`Data` 每个下游适配器一个强类型字段，`NewData(cfg *conf.Clients)` 逐个初始化，`Close` 逐行关闭。`Clients` 配置仍按下游应用分组（`clients.fulfillment.endpoint`），因为 endpoint 是应用级；同一应用的多个 service 共享它。两个下游应用暴露同名 RPC service 时，文件名、适配器类型、`Data` 字段、构造器与 `toBiz` 转换器升级为 `<downstream>_<service>` / `<downstream><Service>` 前缀，避免同包重复声明。没有下游时，壳写 `clients: {}`，让 required 的 `Clients` 消息存在且应用可启动；首个 endpoint 生成时把 `{}` 展开成块。`Bootstrap` 字段号保持 1=server、2=data（预留）、3=clients。

**Status**: accepted (2026-12-13). 取代 `864bc9b` 引入的 map 装配，并修订 ADR-0002/0003 中“Clients 由 grpc-client 与 gen data 双重拥有”的模糊表述。

**Considered Options**:

- 删除 grpc-client，让 `gen data --downstream` 在首个下游时创建壳：被否决。gen data 会承担组件级的 conf/proto/config 写入与 `--adopt` / `app list` 语义，组件边界反而模糊；保留组件后，职责与 postgres/redis 一致：组件装壳，生成器装内容。
- 保留 map 装配：被否决。`Data` 变成连接池，统一关闭循环与每个适配器独占连接的 layout 形态不符；`clientsCfg` 的共享参数掩盖了“一个下游一个强类型适配器”的结构。
- 适配器按下游 app 命名：被否决。layout 的规则是按 RPC service 命名（`fulfillment.v1.StoreService` → `store.go`），同名才升级；按 app 命名会让多 service 下游的名称失真。

**Consequences**:

- 生成后的 `internal/data` 与 xianke `app/interface/staff` 同形：Data 是强类型字段的组装点，连接归各适配器。
- `gen data --downstream` 仍要求先安装 `grpc-client`，错误文案继续给出确切的安装命令。
- 组件安装后、首个下游生成前，应用可以启动（`clients: {}`）；没有下游时 `NewData` 的 `clientsCfg` 参数暂时未使用，但签名与 staff 一致，生成首个下游后立即被使用。
- 旧的 map 形态项目不迁移；这是 pre-release 的 breaking change，重新生成即可。
