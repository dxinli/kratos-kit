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

- 增加 `app new` / `gen data` / `gen api` 时，只需在对应的域包下建子命令子包并在组包 `AddCommand`（形状见 2026-12-11 Update；原文“只建 `internal/app` 单包”的写法已作废）。
- `internal/gen`（组包）import `data` / `api`，共享代码必须放在不反向 import 组包的概念包中，避免 import cycle。
- 命令名是用户可见接口；发布后改名需要兼容别名。

## Update 2026-12-08

`--layer` 已删除；应用名全局唯一，`gen` 通过 `app/service/<app>` / `app/interface/<app>` 定位。应用模板契约见 `0002-app-template-contract.md`。

## Update 2026-12-10

命令树增加 `project init`、`app list`、`app component list/add`。共享代码按概念新增 `internal/meta`（`kratos-kit.toml` 读写与校验）与 `internal/component`（组件目录、清单、装配缝协议与安装）；命令实现仍在 `internal/project`、`internal/app`、`internal/gen`。`app new` 收缩为核心骨架，数据库、sqlc、Redis、下游 client 由组件安装。元数据与组件模型见 `0003-project-metadata-and-components.md`。

## Update 2026-12-11

修正命令包内部结构：**有子命令的组包必须按 kratos `cmd/kratos/internal/proto` 的形状拆成子包**——组包只放 `NewCommand()` 并 `AddCommand` 各叶子，每个叶子命令一个子包，各自导出 `NewCommand()`。单个命令（没有子命令）的域包保持平铺。

目标结构：

```text
internal/
├── project/                 # `new` 单命令，平铺
│   ├── project.go
│   └── init.go              # `project init` 同包
├── app/
│   ├── app.go               # `app` 组命令
│   ├── new/                 # `app new`       → package new
│   ├── list/                # `app list`
│   └── component/
│       ├── component.go     # `app component` 组命令
│       ├── list/            # `app component list`
│       └── add/             # `app component add`
└── gen/
    ├── gen.go               # `gen` 组命令
    ├── data/                # `gen data`
    └── api/                 # `gen api`
```

本 ADR 原文 Consequences 里的“只需建 `internal/app`、`internal/gen/{data,api}`”因此作废：它把 `app` 记成了单包，与上面的规则冲突。

当时的实现理由“`new` 是关键字，不能建 `package new`”是错误判断。`new` 是预声明标识符（predeclared identifier），不是关键字，`package new` 合法；父包用 `appnew "…/internal/app/new"` 之类别名导入即可。

与 kratos 参考的差别只剩一处：kratos 的 `project` 是多组命令所以平铺（`new.go` / `add.go`），我们的 `project` 只有 `init` 一个子命令，不构成“多子命令组”，保持平铺；若将来 `project` 的子命令增多，再按同一规则拆。

命令行为不变，这是纯包边界与导入调整；`Deps` 注入点（`ToolRunner` / `Catalog`）经由各叶子包的 `NewCommandWith` 继续下传。

实现补充：测试随被测实现移动（白盒测试与实现同包，如 `internal/gen/data`、`internal/gen/api`、`internal/app/new`）；跨包共享的黑盒 helper 放测试专用包 `internal/app/apptest`，只被单个测试包使用的白盒 helper 在该包内复制。应用路径、输出根与全局唯一性检查下沉到 `internal/layout`（`AppPaths`、`CheckAvailable`）；`findProjectRoot`、module 路径与 go 版本读取复用 `internal/gomod`，不在命令包里保留重复实现。
