# 数据组件启动契约

postgres、redis、grpc-client 与后续 MQ 等数据组件共用一套配置与启动规则。规则的目的只有一个：配置缺失或无效时在启动期失败，运行时不再出现 nil 句柄或 typed-nil 接口。

## 契约

1. **配置必填由 protovalidate 声明**：组件在 `conf_<component>.proto` 的必填字段上写规则——字符串非空用 `string.min_len = 1`，message 段用 `(buf.validate.field).required = true`，数值用 `gte` / `lte`，跨字段用 message CEL。`Bootstrap.Validate()` 在 `wireApp` 之前执行；`data-init` 片段、组件构造函数与下游适配器不写 nil / 空值检查（ADR-0004）。
2. **构造返回可用句柄或 error**：组件构造函数不得返回 `(nil, nil)`；不得把 nil 句柄存进 `Data`；不得把可能为 nil 的指针赋给接口字段（typed-nil）。构造成功的句柄必须可直接使用。
3. **连通性按组件声明**：同步存储（postgres、redis）在启动时连接/探测，失败即退出；客户端（grpc-client 的下游适配器、后续 MQ）可以惰性连接，连通错误在首次使用时暴露。两种模式都必须写进组件文档。
4. **不设“装了但禁用”态**：v1 不支持 `enabled: false`，也不用空配置表示禁用。需要组件就安装，不需要就不安装；配置必填。某个依赖允许运行期不可用，用惰性客户端，不用空配置。
5. **默认值分两类**：非敏感地址可以有本地默认（redis `127.0.0.1:6379`、下游 endpoint `127.0.0.1:9000`）；DSN、凭据、密钥由环境变量提供，YAML 留空默认，显式空值也失败；不做静默回落。
6. **配置值不兼任“是否设置”的哨兵**：必填字段由规则保证取值合法，生成代码直接使用校验后的值，不写 `> 0`、`!= ""` 之类的分支；确实需要可选语义时用 proto3 `optional` 的 presence，不用 `0` 或空串表示“未设置”。`Bootstrap.Validate()` 之后不存在“值为 0 所以跳过”的配置。

**Status**: accepted (2026-12-14)。关联 ADR-0004。

**Considered Options**:

- 保留空 DSN → nil 池，首次查询 panic：被否决。违反 fail-fast；typed-nil 进入 `DBTX` 接口，错误发生在业务路径。
- 空 DSN 时在仓储构造函数手写判空并返回 error：被否决。ADR-0004 已规定启动配置校验只有一个来源；手写检查会在每个组件重复。
- 所有组件启动时必须连通：被否决。gRPC 的 `NewClient` 非阻塞，MQ producer 通常允许 broker 暂时不可用；强制连通会把异步依赖变成启动依赖。
- 组件配置加 `enabled: false`：被否决。所有消费方都要多一条分支，且“装了但禁用”与 `Data` 字段 `required` 的模型冲突。
- 在生成代码里用 `> 0` 或 `!= ""` 兼作“是否设置”：被否决。`0` 可能是合法配置值，分支会与 proto 的 `gte` 规则冲突，而且校验散落在两处；需要可选语义就用 proto3 `optional`。

**Consequences**:

- postgres 的 `Database.source` 加 `string.min_len = 1`；`conn_max_lifetime` 加 `string.min_len = 1` 与 message CEL 为正；`newDatabasePool` 删除空 DSN 分支与 `> 0` 分支，直接赋值 `MaxConns`、`MinConns`、`MaxConnLifetime`；`Data.db` 在构造成功后恒非 nil；`Data.Tx` 不再手写空值错误。
- redis 已有 `addr` 的 `min_len = 1` 与启动 ping，行为不变。
- grpc-client 的下游适配器在文档中标注为惰性连接；endpoint 已有 `min_len = 1`。
- 新数据组件按同一契约实现；`TestDataComponentsFollowStartupContract` 检查 data 组件的 conf proto 有 protovalidate 规则、Go 模板不出现 `return nil, nil`。
- 端到端测试在空 DSN 与非正 `conn_max_lifetime` 下启动生成的应用，必须在 `Bootstrap.Validate()` 失败。
- 旧项目不迁移：已安装组件的文件不重写；修复只覆盖新生成的项目。

**组件作者检查清单**:

- [ ] 每个必填字符串有 `string.min_len = 1`；每个必填 message 有 `required = true`。
- [ ] 数值有 `gte` / `lte`；跨字段关系有 message CEL。
- [ ] 生成代码直接使用校验后的配置，没有 `> 0` / `!= ""` 哨兵分支；可选语义用 proto3 `optional`。
- [ ] 构造函数返回可用句柄或 error；没有 `(nil, nil)`、nil 字段、typed-nil。
- [ ] 在组件文档里写明 `probe` 还是 `lazy`。
- [ ] 有测试覆盖空必填配置的启动失败。