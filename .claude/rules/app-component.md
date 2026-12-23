---
paths:
  - "internal/command/app/component/**"
  - "internal/command/app/list/**"
  - "internal/command/app/internal/**"
  - "internal/component/**"
---

# app component 域规则

实现规格：`docs/spec/component.md`；`app list` 见 `docs/spec/app.md`；文件归属见 `docs/spec/conventions.md`；决策见 `docs/adr/0013-component-owned-dev-infrastructure.md`；术语查 `GLOSSARY.md`（组件、组件目录、装配缝、工具声明、数据组件启动契约、中间件、外部组件）。

- 组件目录内嵌在 `internal/component/catalog/<name>/`，项目不携带、不覆盖；v1 不暴露 `--from`，`source` 只写 `embedded`。
- 项目级贡献由组件拥有：`[dev] compose/env/script` 渲染到 `deploy/compose/dev/`，`[gen] script/files` 渲染到 `script/gen.d/<component>.sh` 与项目根 `gen.files`，`[setup] script` 渲染到 `script/setup.d/<component>.sh`；layout 只保留通用 compose/env/gen/setup 调度入口。单一方向 preset → 组件，preset 不重复声明这些事实。
- 组件只允许修改声明的装配缝，标记之外不改；seam 声明 `layers` 时安装与 `app list --check` 都按层过滤；`--check` 必须渲染片段并与目标内容比较，不能只检查 marker。
- 装配缝全部追加式：片段行插在标记之后；`middleware-*` 槽位顺序固定（tracing → logging → auth）；片段已应用即跳过，重跑幂等。
- 配置 proto：`Data` 消息与 `Data data = 2` 由首个声明 Data 字段的数据组件按需创建；每个组件一个 `conf_<component>.proto`，组件只写 message 体，kit 维护文件头、import 与字段号；`Bootstrap` 的 1、2 保留给 `server`、`data`，组件与 `clients` 字段从 3 起，同消息字段号不得重复。
- 启动配置校验只由 `Bootstrap.Validate()` 的 protovalidate 规则完成；`data-init` 片段、组件构造函数与下游适配器不得手写 nil / 空值校验，也不得用 `> 0` / `!= ""` 作“未设置”哨兵（可选语义用 proto3 `optional`）。
- 组件构造函数返回可用句柄或 error；禁止 `(nil, nil)`、nil 句柄与 typed-nil 进接口；v1 不支持“装了但禁用”。
- `grpc-client` 只装客户端壳与接缝；`Data` 不得用 map 存连接，强类型下游字段、适配器与 endpoint 归 `gen data --downstream`；每个适配器独占连接并自己关闭。
- 中间件本身不是组件；`logging` / `tracing` / `auth` 通过 server 装配缝安装，核心中间件固定 `recovery` → `validation`，组件不得重排。
- `client-contract` 是独立客户端契约组件（interface 层、`rule_packs = ["interface-client"]`），拥有 `buf.gen.client.yaml`、`clients/packages/types` 清单、TS/OpenAPI 生成钩子与 pnpm setup 钩子；规则仍在 `interface-client` 能力规则包。`sqlc` 拥有 sqlc 生成钩子与迁移适用性/执行钩子，layout 不出现 sqlc/goose/`migrations/` 耦合；迁移调度只调用组件钩子。
- MQ 组件（v1 仅 `rocketmq`）：一 broker 一组件，不引入多 broker 抽象层或 `tx7do/kratos-transport`；订阅桩 `internal/data/rocketmq_handlers.go` 只写一次、不覆盖；消费者挂入 `app-params` / `app-servers`；只做标准同步发送与 push 消费。
- 工具版本：已有 `go.mod` / `mise.toml` 条目不改、不升级，缺失才写默认版本，低于 `min` 报错；Go 工具的版本与负责它的 Go module 共用一条 `require`，并补 `tool` 指令，调用走 `go tool <name>`；非 Go 工具走 `mise`（精确 `spec` key，禁止裸名）；多组件合并声明时默认与 min 取最高。
- 安装四态：齐全幂等、缺项补齐（不覆盖已有文件）、全新安装、已有文件但未登记报错（`--adopt` 只登记并补装配缝）；项目级贡献文件同样按缺失创建、已有不覆盖、多应用共享同内容复用、未登记冲突报错，纳入 `--dry-run`/`--check` 与回滚；无文件写入的新组件安装仍需登记元数据。顺序为渲染 → 快照 → 写盘与依赖/工具条目 → 工具预检 → buf（仅改动 proto）→ tidy → wire → build → 写元数据；失败回滚。
- 验证：`go test ./...`、`go test -race ./...`；涉及生成项目时在临时目录 `go build ./...`。
