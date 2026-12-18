# CLI 布局与命令树

## Update 2026-12-18

`app new` 增加 `--admin`：应用层新增 `admin`，输出到 `app/admin/<name>`，元数据记 `layer = "admin"`。`admin` 复用 `service` 模板与全部行为（gRPC 端口、组件、`gen data` 表模式、`gen proto`、`gen api`），仅输出目录与层名不同；应用仍通过全局唯一的名字定位，定位路径增加 `app/admin/<app>`。应用模板契约见 `0002-app-template-contract.md`。

`kratos-kit` 采用根 `main.go` 拥有命令树、`internal/command/<domain>` 领域包的组织方式（kratos 形），而不是 cobra 生成器的单包 `cmd/`。`project new` 实现在 `internal/command/project/new`，用户命令是 `kratos-kit project new`；应用骨架命令是 `kratos-kit app new <name>`；代码生成是 `kratos-kit gen data <app>` / `kratos-kit gen proto <app>` / `kratos-kit gen api <app>`，应用名用位置参数，`--layer` 只在同名应用并存时消歧。根命令与测试接缝放在 `main.go` / `main_test.go`，各命令包导出 `NewCommand(...)`，依赖作为参数，从 Cobra 的 `OutOrStdout` / `ErrOrStderr` 取输出流，不保留 `internal/cli` 或 `execute.go`。

## Considered Options

- **cobra 生成器单包 `cmd/`**：入口简单，但装不下 schema 解析、AST 追加、模板等实现，且 kratos 参考也不是这个形状。
- **`cmd/kratos-kit/main.go` + `internal/`**：kratos 是库仓库、CLI 只是它的一个命令；kratos-kit 整个模块就是工具，根 `main.go` 更直接。
- **`internal/cli.Execute`**：`main` 包不可被 import，它曾作为进程内测试接缝；改为 `main_test.go` + 命令包 `NewCommand` 后不再需要。
- **命令名**：考虑过 `project new`、`new app`、`gen data-layer`、`data gen` 等；最初保留 `new` 的 kratos 平铺入口；2026-12-11 起改为 `project new`，让命令树与领域树同构（`new` 与 `init` 同属 project 领域），`app new` 消除裸名词歧义，`gen data` / `gen proto` / `gen api` 通过 `Long` 与 `Example` 补语义。
- **`--app <name>` 标志**：应用名是必填输入，改为位置参数，与 `project new <dir>`、`app new <name>` 一致，也避免 flag 承担必填标识。
- **`internal/pkg/...` 或 `internal/base`**：`internal` 已表达私有，`pkg` 没有额外语义；`base` 容易变垃圾桶。共享代码按概念命名（`internal/apppath`、`internal/rewrite`、`internal/proto`、`internal/repo`），出现第二个调用方再抽。

## Consequences

- 增加 `app new` / `gen data` / `gen proto` / `gen api` 时，只需在对应的域包下建子命令子包并在组包 `AddCommand`（形状见 2026-12-11 Update；原文“只建 `internal/app` 单包”的写法已作废）。
- `internal/command/gen`（组包）import `data` / `api`，共享代码必须放在不反向 import 组包的概念包中，避免 import cycle。
- 命令名是用户可见接口；发布后改名需要兼容别名。`new` → `project new` 发生在无 tag/release 阶段，未保留别名。

## Update 2026-12-08

`--layer` 已删除；应用名全局唯一，`gen` 通过 `app/service/<app>` / `app/interface/<app>` 定位。应用模板契约见 `0002-app-template-contract.md`。

## Update 2026-12-10

命令树增加 `project init`、`app list`、`app component list/add`。共享代码按概念新增 `internal/meta`（`kratos-kit.toml` 读写与校验）与 `internal/component`（组件目录、清单、装配缝协议与安装）；命令实现仍在 `internal/command/project`、`internal/command/app`、`internal/command/gen`。`app new` 收缩为核心骨架，数据库、sqlc、Redis、下游 client 由组件安装。元数据与组件模型见 `0003-project-metadata-and-components.md`。

## Update 2026-12-11

修正命令包内部结构：**有子命令的组包（包括只有 1 个子命令的 `project`）必须按 kratos `cmd/kratos/internal/proto` 的形状拆成子包**——组包只放 `NewCommand(...)`（默认 `RunE` 为 `cmd.Help()`）并 `AddCommand` 各叶子，每个叶子命令一个子包，各自导出 `NewCommand(...)`。没有子命令的域包保持平铺。

目标结构：

```text
internal/
├── command/
│   ├── project/
│   │   ├── project.go       # `project` 组命令
│   │   ├── new/             # `project new`
│   │   └── init/            # `project init`
│   ├── app/
│   │   ├── app.go           # `app` 组命令
│   │   ├── new/             # `app new`       → package new
│   │   ├── list/            # `app list`
│   │   └── component/
│   │       ├── component.go # `app component` 组命令
│   │       ├── list/        # `app component list`
│   │       └── add/         # `app component add`
│   └── gen/
│       ├── gen.go           # `gen` 组命令
│       ├── data/            # `gen data`
│       ├── proto/           # `gen proto`
│       └── api/             # `gen api`
├── apppath/                 # 应用路径、输出根与唯一性检查
├── layout/                  # --layout 模板源：解析、ref/commit 钉扎、tracked entries、元数据记录
└── ...                      # 其他共享概念包（meta、component、proto、rewrite、tool 等）
```

本 ADR 原文 Consequences 里的“只需建 `internal/app`、`internal/gen/{data,api}`”因此作废：它把 `app` 记成了单包，与上面的规则冲突。

当时的实现理由“`new` 是关键字，不能建 `package new`”是错误判断。`new` 是预声明标识符（predeclared identifier），不是关键字，`package new` 合法；父包用 `projectnew "…/internal/command/project/new"` 之类别名导入即可。`package init` 也合法，但 import 时必须起别名（`projectinit`），否则与特殊函数名 `init` 冲突。

kratos 的 `project` 包放的是根级命令（`new.go` / `add.go`），不存在 `project` 父组；我们的 `project` 是真正的组命令（`project new` / `project init`），所以按组包规则拆。之前“只有 `init` 一个子命令，不构成多子命令组”的说法作废：规则的门槛是“有子命令”，不是“多子命令”。

`new` 与 `init` 同属 project 领域，CLI 从 `kratos-kit new` 改为 `kratos-kit project new`；根级 `new` 删除。这是唯一一次用户可见的命令名变更；仓库无 tag/release，未保留别名。

每个命令包只导出恰好一个 `NewCommand(...)`，依赖作为参数；`NewCommandWith` 已删除。`main.NewDeps()` 是唯一生产实现选择点，`Deps` 只作为 `executeWith` 的测试接缝。

实现补充：测试随被测实现移动（白盒测试与实现同包，如 `internal/command/gen/data`、`internal/command/gen/api`、`internal/command/app/new`、`internal/command/project/new`、`internal/command/project/init`）；项目命令的黑盒 fixture 放 `internal/command/project/internal/projecttest`，app 子树的黑盒 helper 放 `internal/command/app/internal/apptest`。应用路径、输出根与全局唯一性检查下沉到 `internal/apppath`（`AppPaths`、`CheckAvailable`）；`--layout` 模板源、ref/commit 钉扎与元数据记录下沉到 `internal/layout`（`Source`、`Resolve`、`Record`）；`findProjectRoot`、module 路径与 go 版本读取复用 `internal/gomod`，不在命令包里保留重复实现。

## Update 2026-12-11（命令命名空间）

命令实现从 `internal/<domain>` 迁到 `internal/command/<domain>`，让“命令”与“工具”在目录上可区分，而不是靠包名记忆。规则按层级统一：

- `internal/command/**` 中**不含 `internal` 段**的包是命令节点，必须恰好导出一个 `NewCommand(...)`，并与 Cobra 命令树一一对应。
- 命令子树私有的工具/资源放 `<子树>/internal/<name>`（如 `internal/command/app/new/internal/templates`、`internal/command/app/internal/apptest`）。Go 的 `internal` 可见性保证只有该子树能 import，无需另造约定。
- 共享领域工具放顶层 `internal/<concept>`（`component`、`apppath`、`layout`、`meta`、`proto`、`rewrite`、`tool` 等），且不得 import `internal/command/**`；依赖方向单向：命令 → 共享工具，私有工具 → 所属命令子树。
- 应用路径包由 `internal/layout` 改名 `internal/apppath`，避免与 `--layout` 模板源概念（GLOSSARY 的 `layout`）撞名。
- 布局测试检查上述规则：命令节点恰好一个 `NewCommand(...)`、禁止 `NewCommandWith`、cobra 只在命令区、顶层工具不 import 命令。

命名空间迁移本身是纯路径移动，命令名、flag、help 文本与退出码不变；`new` → `project new` 是随后的一次独立 CLI 变更，见上。
