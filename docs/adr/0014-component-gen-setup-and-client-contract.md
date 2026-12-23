# 组件拥有生成/安装贡献，客户端契约独立成组件

## 背景

ADR-0013 把本地开发基础设施（compose/env/DSH 钩子）移到组件侧后，layout 仍保留了三类能力耦合：

- `gen.mk` 写死 `SQLC := go tool sqlc`、`gen.sqlc`、`gen.run` 的 `proto → sqlc → wire` 顺序与注释；
- `gen.mk` 写死 `CLIENT_APP_DIRS` / `gen.buf.client`、`buf.gen.client.yaml`、`clients/packages/types` 与 pnpm/Node 安装步骤，这些只对 interface 契约消费能力有意义；
- `deploy.mk` / `deploy.sh` 通过 `wildcard app/**/migrations` 与 `migrations/` 目录约定推断迁移应用，且 `app_dsn_var` 写死 `_DATABASE_DSN` 命名。

这些事实都属于可选能力而非 layout 核心骨架，导致 `minimal` 项目仍携带未使用的客户端契约模板/TS 包/pnpm 工具链，也导致新增数据或客户端能力必须改 layout。

## 决策

延续“单一方向 preset → 组件”：

1. 组件清单增加 `[gen]` 与 `[setup]`：
   - `gen.script` → `script/gen.d/<component>.sh`；`gen.files` 按项目根相对路径安装（如 `buf.gen.client.yaml`、`clients/packages/types/{package.json,pnpm-lock.yaml}`）；
   - `setup.script` → `script/setup.d/<component>.sh`。
   - 与 `dev` 共享项目级文件安装四态、共享同内容复用、`--dry-run`/`--check`、回滚与 `--adopt` 语义；无文件写入的新组件安装以 registration change 记录元数据。
2. layout 只保留通用调度：
   - `gen.mk` 固定 `gen.buf → gen.components → gen.wire`，`gen.components` 按组件名顺序执行 `script/gen.d/*.sh`；
   - `tools.mk` 的 `tools.install` 依次执行 Go/mise/`script/setup.d/*.sh`；不再写死 pnpm 路径或工具；
   - `deploy.mk` / `deploy.sh` 不再发现 `migrations/`：迁移适用性、DSN、环境变量与迁移执行全部通过组件钩子（`KRATOS_MIGRATE_APPLIES_HOOKS`、`KRATOS_DSN_HOOKS`、`KRATOS_ENV_HOOKS`、`KRATOS_PREPARE_HOOKS`、`KRATOS_MIGRATE_HOOKS`）完成。
3. 能力归属：
   - `sqlc` 增加 `gen.script`（对含 `sqlc.yaml` 的 service/admin 应用执行 `go tool sqlc generate`）与迁移适用性钩子；
   - 新增独立组件 `client-contract`（category `client`，仅 interface 层，`rule_packs = ["interface-client"]`），拥有 `gen.files`（`buf.gen.client.yaml`、`clients/packages/types` 清单）、TS/OpenAPI 生成钩子、pnpm setup 钩子与 `protoc-gen-openapi` mise 工具声明；
   - 能力规则包（`interface-client` 等）继续只承载规则文档；客户端契约生成的文件/工具/钩子由组件承载，preset 只选择组件。
4. 内建 `default` preset 的 `profiles.interface.components` 增加 `client-contract`，保持默认组合具备 TS/OpenAPI 生成；`minimal` 不包含。
5. layout 删除 `buf.gen.client.yaml`、`clients/packages/types/*`、`mise.toml` 的 `protoc-gen-openapi`、`gen.mk` 的 sqlc/client 生成目标、`tools.mk` 的 pnpm 安装/PATH、CI workflow 的 Node/pnpm setup actions 与 `deploy.mk` 的 `MIGRATING_APPS`；相关文档/模板/测试同步改为组件驱动。

## 取舍

- **归并到 `grpc-client` 组件**：可少一个组件，但 `grpc-client` 是 BFF 下游 gRPC 客户端能力，与面向前端的 TS/OpenAPI 契约生成职责不同；被否决。
- **新增一个“客户端契约能力规则包”**：规则包不安装文件/工具/钩子；改为组件承载，规则仍复用已有 `interface-client` 包。
- **保留 gen.mk/tools.mk/CI 中的组件命令但加条件检查**：仍会让 layout 携带组件路径与工具名称，新增/替换能力仍需改 layout；被否决。
- **CI 依赖具体组件路径配置缓存**：改为 `make tools.install` 统一调用组件 setup 钩子，CI YAML 不再写死 Node/pnpm 文件路径或使用特定组件的 setup action。

## 影响

- 组件清单解析/校验新增 `gen`/`setup`；安装引擎的项目级贡献目录扩展为 `deploy/compose/dev/`、`script/gen.d/`、`script/setup.d/` 与 `gen.files`；`app list --check` 与 `project new --resume` 检查这些路径。
- default preset 组件清单与蓝图计划/golden/文档同步加入 `client-contract`；minimal 与未安装组件的项目不出现任何客户端契约文件。
- 旧项目/外部 layout 兼容：已有 layout 文件与脚本不被改写；后续组件安装只写 component-owned 路径，已有不同内容需 `--adopt` 或手动处理。

**Status**: accepted (2026-12-23)。扩展 ADR-0013 的组件项目级贡献模型；关联 ADR-0013、ADR-0010。
