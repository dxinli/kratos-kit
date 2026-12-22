# 项目元数据（`kratos-kit.toml`）

## 文件与权威性

- 位置：项目根 `kratos-kit.toml`，TOML，顶层 `schema = 1`。
- kit 是唯一写入者；人/agent 只读。手工编辑不受支持：下一次 kit 写入会规范化为 kit 生成的形式，读命令校验并报错而不是猜测。
- kit 在文件头生成只读说明注释（TOML 注释，不参与解析）：声明本文件记录当前已生成的应用与已安装组件，未登记的组件尚未安装，`docs/` 描述当前项目文档（生成后在显式渲染时更新），组件相关目录、配置与规则仅在对应组件安装后适用，并列出查看现状的命令。

## 结构

```toml
schema = 1

[project]
name = "xianke"
layout = "../xianke/layout"   # 本地路径相对项目根；git URL 原样；内建为 "builtin"
# ref = "main"                # 仅 git URL layout
# commit = "..."              # 仅 git URL layout，解析后记录
preset = "default"            # 可选；内建名称、本地路径（相对项目根）或 git URL
# preset_ref = "main"         # 仅 git URL preset
# preset_commit = "..."       # 仅 git URL preset，解析后记录

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "layout/fulfillment"

[[app.component]]
name = "postgres"
source = "embedded"
```

- `project`：`name`、`layout`，可选 `ref` / `commit`（仅 git URL layout）；可选 `preset` 及 `preset_ref` / `preset_commit`（仅使用 preset 时写入）。
- `app`：`name`、`layer`、`port`、`image`。
- `app.component`：`name`、`source`；v1 只写 `source = "embedded"`。`ref` / `commit` 仅为外部组件协议保留，当前版本不写入；解析器要求 TOML 只含已知 key。
- `layer` 取值：`service`、`admin`、`interface`。`admin` 与 `service` 除目录与层名外行为完全一致，`project init` 默认端口同为 9000。

### 可选 preset 来源与 schema 兼容策略

- **不升 schema**：保持 `schema = 1`，`[project].preset`、`preset_ref`、`preset_commit` 为可选字段，出现与否都合法。原因：旧项目与代码只需接受新增可选 key，不需要迁移；schema 升到 2 会与“升级 kit 不破坏旧项目、迁移显式 opt-in”冲突。
- 值规则：
  - 内建预设：`preset = "default"` 或 `"minimal"`，不写 `preset_ref` / `preset_commit`（出现报错）。
  - 外部本地目录：`preset = "../presets/default"`，相对项目根、正斜杠保存；不写 ref/commit。
  - 外部 git URL：`preset = "https://..."`，记录解析后的 `preset_ref` 与 `preset_commit`；只写 URL+ref+commit，不记录 `extends` 继承链或合并后的预设内容。
- 写入时机：
  - `project new --preset ...`（或蓝图引用 preset）成功后随初始元数据写入对应来源；`project new` 未用 preset 时不写任何 preset 字段。
  - 旧项目经显式 `docs render --preset <ref>` 成功后写入解析后的 preset 来源（仅此 opt-in 路径会新增字段；失败回滚不写）。
  - `project init` 不探测、不写 preset；`project init --reconcile` 保留已有 project 条目的 preset 字段；其它命令（`app new` / `app component add` / `gen *` / `app list`）不改写 preset 字段（重写规范化时原值保留）。
- 读取兼容：
  - 没有 preset 字段的旧 `schema = 1` 项目完整受支持，所有既有命令行为不变、不警告、不要求迁移；需要 preset 的命令（如 `docs render` 无 `--preset`）给出可执行提示，而不是报元数据损坏。
  - 未知 key 仍报错（含拼写错误的 `preset_ref` 等）；`preset_ref`/`preset_commit` 在没有 `preset` 或 `preset` 非 git URL 时报错。
  - 元数据解析不访问网络/外部路径；只校验值形状；需要解析预设内容的命令（`docs render`、`project new`）才解析并校验来源存在/可克隆，解析失败报 `preset_not_found` / `invalid_preset`。
- 旧项目迁移不自动发生：升级 kit 不会改写已有 `kratos-kit.toml` 或文档；用户可显式运行 `docs render --preset <ref>` 选择启用新流程。消费者迁移步骤见 [migration.md](../migration.md)。

## 不记录的内容

- `module`：`go.mod` 是权威。
- `env_prefix`：由 name 派生。
- 时间戳。
- 组件版本与依赖版本：以 `go.mod` / `mise.toml` 为准。
- 预设继承链、合并后的 profile/策略/规则包、预置应用、蓝图内容、渲染文档清单或哈希：这些是输入或派生内容，不写入元数据。
- 中间件安装状态：`recovery` / `validation` 是核心固定项，其他中间件由组件安装；组件记录在 `app.component` 中，不单独记录中间件。

## 写入时机与缺失处理

- `project new` 成功后写项目元数据（含可选 preset 来源）；`app new` / `app component add` 成功后追加或更新；失败回滚，元数据最后写。
- `docs render --preset` 对无 preset 旧项目显式 opt-in 时，渲染成功后写入 preset 来源（元数据最后写，失败连同文档回滚）。
- `project new` 排除 layout 自带的 `kratos-kit.toml`，始终写自己的一份。
- 除 `project new` 与 `project init` 外，读写 app 的命令（`app new`、`app list`、`app component`、`gen data`、`gen proto`、`gen api`）在元数据缺失时报错并提示先运行 `project init`；这些命令不自动创建元数据。`docs render` / `docs check --adr` 同样需要项目元数据（`docs check --adr --adr-dir` 可在无项目时显式指定目录）。
- `app list --check` 的漂移定义见 [app.md](app.md)；文档检查独立且 opt-in，见 [docs-render.md](docs-render.md)。