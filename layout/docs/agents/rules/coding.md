# 编码与契约约束

本文件是代码组织、API、配置与测试核心约束的唯一正文；条目编号稳定，供评审与 agent 引用。设计背景、实现落点与理由见
[`docs/spec/architecture.md`](../../spec/architecture.md) 与 `docs/adr/`。

## 1 架构与代码组织

### 1.1 结构与边界

- **ARCH-struct-01**：`pkg/` 只放与业务无关的机制（如共享客户端包装、验签、重试、熔断），不放业务端口或业务逻辑。
- **ARCH-struct-02**：跨服务只经 `api/<svc>/v1` 的 gRPC 契约；不读别的服务的库。

### 1.2 依赖方向

适用范围：本节导入白名单只约束项目内手写代码与项目内包（含子包）；组件装配缝与生成物（`wire_gen.go`、`*.pb.go`）的 import 不受限。项目内依赖方向由 `make lint` 检查（`script/boundary-check.sh`；`pkg→app` 与 `app→tools` 由 `depguard`）。

- **ARCH-dep-01**：`cmd` 只可 import `conf`、各层 `ProviderSet`、`observability`；不得承载业务规则或具体查询。
- **ARCH-dep-02**：`server` 只可 import 本服务 `api` 生成代码、`service`、`conf`、`observability`、`pkg`。
- **ARCH-dep-03**：`service` 只可 import 本服务 `api` 生成代码、`biz`、`pkg`。
- **ARCH-dep-04**：`biz` 只可 import `pkg`、本服务 `api` 的 `ErrorReason` 常量。
- **ARCH-dep-05**：`data`（gRPC 领域服务 `service` / `admin`）只可 import `biz`、`conf`、`pkg`。
- **ARCH-dep-06**：`data`（接入层）只可 import `biz`、下游 `api`、`conf`、`pkg`。
- **ARCH-dep-07**：不 import 兄弟单元 `app/*/*/internal/**`。
- **ARCH-dep-08**：`pkg/**` 不 import `app/**`。
- **ARCH-dep-09**：外部依赖的窄端口与实现放使用它的服务内，不集中到 `pkg/`。
- **ARCH-dep-10**：第三方库按分层职责选用且不设白名单：持久化（驱动/ORM/数据库客户端）只在领域服务 `data`，下游客户端只在 `data`，`biz` 只依赖抽象端口与纯计算库，`service` / `server` 不直连存储与下游。

### 1.3 分层职责

- **ARCH-layer-01**：每层 `ProviderSet` 与构造器同包；新增构造器只改本层 `ProviderSet`，`wire.go` 不动。
- **ARCH-layer-08**：三类应用（`service`、`admin`、`interface`）都必须保持 Kratos 的 `cmd` + `configs` + `internal/{conf,server,service,biz,data}` 形态；不允许领域服务写 HTTP 或接入层直连数据库的混合形态。
- **ARCH-layer-09**：`biz` 定义并返回对外错误；跨层共享的业务守卫由 `biz` 定义，其他层复用。
- **ARCH-layer-10**：`data` 只把已知基础设施错误翻译成 `biz` 守卫或原样上抛，不造业务 reason，也不重复定义同义守卫。
- **ARCH-layer-11**：`service` 只做协议转换、原样返回错误；不重新分类、不改写 message。
- **ARCH-layer-13**：错误判定：公开契约用 Kratos `errors.Is/Code/Reason`；已知类型用 `stderrors.AsType[T]`；根因用 `stderrors.Is/As` 与 `WithCause`/`%w`；同文件 Kratos 保持包名 `errors`，标准库别名 `stderrors`。
- **ARCH-layer-14**：启动配置/装配错误可直接 `fmt.Errorf` 并终止，不参与跨层 `errors.Is`。
- **ARCH-layer-15**：仓储与适配器具体类型不导出，构造器返回 `biz` 接口；不用 `wire.Bind`。

### 1.4 文件与命名

- **ARCH-name-01**：`biz.go`、`service.go`、`server.go` 只放对应层 `ProviderSet`；包注释放该包主文件，不放 `ProviderSet` 文件。
- **ARCH-name-02**：一个 RPC service 一个文件；一个用例一个文件；一个仓储或适配目标一个文件；不按 `interface.go`、`impl.go`、`types.go` 机械拆分。
- **ARCH-name-03**：转换函数是包级函数：`data` 侧 `toBiz<X>`（存储行或下游 proto → biz），`service` 侧 `toProto<X>`（biz → proto）；不在 DTO/DO 上挂转换方法。
- **ARCH-name-04**：运行期错误一律返回；只有启动期失败（配置读取/校验、wire 装配、`app.Run` 启动）可以 `panic`/终止进程。
- **ARCH-name-05**：不建 `utils`/`common` 包兜业务；共享机制放 `pkg/`，业务逻辑放 `biz`。

### 1.5 实现边界

- **ARCH-stack-02**：除已选定的数据生成组件生成物外，不引入生成的 DAO / handler / 校验代码；校验规则在 proto 运行时执行。

### 1.6 kratos-kit 使用约束

- **ARCH-kit-01**：新增应用只经 `kratos-kit app new <name> --service|--admin|--interface` 生成；禁止手工新建或复制应用目录。
- **ARCH-kit-02**：安装组件前必须先用 `kratos-kit app component list` 核对组件名、允许层、requires、generator 与 rule_packs，并用 `kratos-kit app component list <app>` 确认已装状态；组件只经 `kratos-kit app component add <app> <component>...` 安装，不手工修改 conf/config/装配缝或绕过层限制。
- **ARCH-kit-03**：已有组件文件但未登记时先运行 `kratos-kit app list --check` 确认漂移，再按提示用 `kratos-kit app component add <app> <component> --adopt` 登记并补装配缝；不手工编辑 `kratos-kit.toml`（元数据写入约束见 TOOL-07）。
- **ARCH-kit-04**：标准 CRUD proto 先运行 `kratos-kit gen proto <app>`，再运行 `kratos-kit gen api <app>`；`gen proto` 不运行 buf/wire。
- **ARCH-kit-05**：结构性变更完成后用 `kratos-kit app list --check` 校验登记表与文件系统一致；生成/安装命令的 `--dry-run` 与 `--check` 互斥，`--adopt` 只登记已有文件、不重写叶子文件。

## 2 API 约束

端点、字段与业务 reason 清单以 `api/<svc>/v1/*.proto` 为准；契约与生成机制见 [`architecture.md`](../../spec/architecture.md) §5。

### 2.1 定义与生成

- **API-def-01**：先写 proto（`api/<svc>/v1/`）契约，再生成服务端与客户端；禁止手写路由或 HTTP 结构体。
- **API-def-02**：一个 `.proto` 只声明一个 `service`，全部方法同文件；按资源拆多个 `service`；纯枚举文件（如 `error_reason.proto`）不声明 `service`。
- **API-def-03**：HTTP 映射显式声明；路径 `/v1/<resource>`；动作型 RPC 用 `:verb` 后缀。
- **API-def-04**：请求/响应不复用领域内部结构；字段与 `GLOSSARY.md` 对齐，禁止同义异名。

### 2.2 错误

- **API-err-01**：对外错误用源文件顶部错误守卫定义：`var ErrX = errors.NotFound(reason, message)`（按语义选 Kratos `errors` helper，如 `BadRequest`/`Forbidden`/`InternalServer`），同文件多个守卫用单个 `var ( ... )` 多变量声明；调用点返回守卫，不即席构造。客户端会按 reason 分支的业务 reason 登记在 `error_reason.proto` 的 `ErrorReason` enum（守卫内用 `.String()`）；其他 reason 不进 enum，在守卫内用稳定字面量（如 `"USER_NOT_FOUND"`）；不定义独立 reason 常量。禁止把标准库 `stderrors.New` / `fmt.Errorf` 直接作为对外错误；不用 `protoc-gen-go-errors`。
- **API-err-02**：`code` 使用 HTTP 状态，`message` 使用随服务发布的中文文案；禁止数字业务码和 `message_key`；客户端按 `reason` 分支、按 `code` 判断可重试性、展示 `message`；文案表只承载非错误文案；传输失败 `reason` 可为空。
- **API-err-03**：`ErrorReason` enum 值只增不改名、不复用编号；废弃值保留并标 `deprecated`。
- **API-err-04**：业务拒绝用带 `ErrorReason` 的守卫；范围/归属失败用 `*_NOT_FOUND`（404，不泄露存在性）；缺权限 403；未认证 401；参数校验 400 `VALIDATOR`；限流 429；内部/未预期 500；依赖不可用/超时 503/504。

### 2.3 版本与兼容

- **API-ver-01**：只有 `v1`；只增不破：加字段、加 RPC 允许；删字段、改类型、改语义禁止；客户端必须容忍未知字段；`int64` 在 JSON 中为字符串。
- **API-ver-02**：废弃走 proto `deprecated` + 保留至少 1 个发布周期 + 以客户端版本下线数据为依据，再删。
- **API-ver-03**：后端先行、前端滞后；禁止同窗口发布破坏性变更。

## 3 配置约束

- **CFG-01**：启动配置只由 Kratos `config` 从 `configs/config.yaml` + 环境变量读一次。
- **CFG-02**：配置结构由 `internal/conf/conf.proto` 经 `buf.gen.config.yaml` 生成 `conf.pb.go`；手写 `validate.go`（启动校验入口）与 `helpers.go`（时长等字段解析）。
- **CFG-03**：proto 只描述结构，默认值留在 YAML；密钥、DSN、下游地址走环境变量，用 `${KEY:default}` 占位符落入嵌套字段。
- **CFG-04**：启动配置校验只由 `Bootstrap.Validate()` 的 protovalidate 规则完成，在 wire 之前失败；生成代码直接使用校验后的值，不手写 nil / 空值哨兵校验（可选语义用 proto3 `optional`）。
- **CFG-05**：环境变量键按 app 名大写下划线前缀命名（如 `<APP>_<KEY>`）。

## 4 测试约束

- **TEST-01**：单元测试面向 `biz` 纯逻辑（状态迁移、规则求值、分配、守卫、权限判定），表驱动；命令 `make test`。
- **TEST-02**：集成测试连接真实依赖并覆盖跨服务事务；测试隔离与迁移准备由对应能力规则约定；命令 `make test-integration`。
- **TEST-03**：端到端按项目需要补充 staging 冒烟。
