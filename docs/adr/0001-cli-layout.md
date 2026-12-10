# CLI 布局与命令树

kratos-kit 采用根 `main.go` 拥有命令树、`internal/<domain>` 领域包的组织方式（kratos 形），而不是 cobra 生成器的单包 `cmd/`。`new` 实现在 `internal/project`，用户命令仍是 `kratos-kit new`；应用骨架命令是 `kratos-kit app new <name>`；代码生成是 `kratos-kit gen data <app>` / `kratos-kit gen api <app>`，应用名用位置参数，`--layer` 只在同名应用并存时消歧。根命令与测试接缝放在 `main.go` / `main_test.go`，各命令包导出 `NewCommand()`，从 Cobra 的 `OutOrStdout` / `ErrOrStderr` 取输出流，不保留 `internal/cli` 或 `execute.go`。

## Considered Options

- **cobra 生成器单包 `cmd/`**：入口简单，但装不下 schema 解析、AST 追加、模板等实现，且 kratos 参考也不是这个形状。
- **`cmd/kratos-kit/main.go` + `internal/`**：kratos 是库仓库、CLI 只是它的一个命令；kratos-kit 整个模块就是工具，根 `main.go` 更直接。
- **`internal/cli.Execute`**：`main` 包不可被 import，它曾作为进程内测试接缝；改为 `main_test.go` + 命令包 `NewCommand` 后不再需要。
- **命令名**：考虑过 `project new`、`new app`、`gen data-layer`、`data gen` 等；保留 `new` 的 kratos 平铺入口，`app new` 消除裸名词歧义，`gen data` / `gen api` 通过 `Long` 与 `Example` 补语义。
- **`--app <name>` 标志**：应用名是必填输入，改为位置参数，与 `new <dir>`、`app new <name>` 一致，也避免 flag 承担必填标识。
- **`internal/pkg/...` 或 `internal/base`**：`internal` 已表达私有，`pkg` 没有额外语义；`base` 容易变垃圾桶。共享代码按概念命名（`internal/layout`、`internal/rewrite`、`internal/proto`、`internal/repo`），出现第二个调用方再抽。

## Consequences

- 增加 `app new` / `gen data` / `gen api` 时，只需建 `internal/app`、`internal/gen/{data,api}` 并在根 `main.go` 各加一行 `AddCommand`。
- `internal/gen`（组包）import `data` / `api`，共享代码必须放在不反向 import 组包的概念包中，避免 import cycle。
- 命令名是用户可见接口；发布后改名需要兼容别名。

## Update 2026-12-08

`--layer` 已删除；应用名全局唯一，`gen` 通过 `app/service/<app>` / `app/interface/<app>` 定位。应用模板契约见 `0002-app-template-contract.md`。

## Update 2026-12-10

命令树增加 `project init`、`app list`、`app component list/add`。共享代码按概念新增 `internal/meta`（`kratos-kit.toml` 读写与校验）与 `internal/component`（组件目录、清单、装配缝协议与安装）；命令实现仍在 `internal/project`、`internal/app`、`internal/gen`。`app new` 收缩为核心骨架，数据库、sqlc、Redis、下游 client 由组件安装。元数据与组件模型见 `0003-project-metadata-and-components.md`。
