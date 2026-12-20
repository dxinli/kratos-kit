# 项目元数据（`kratos-kit.toml`）

## 文件与权威性

- 位置：项目根 `kratos-kit.toml`，TOML，顶层 `schema = 1`。
- kit 是唯一写入者；人/agent 只读。手工编辑不受支持：下一次 kit 写入会规范化为 kit 生成的形式，读命令校验并报错而不是猜测。
- kit 在文件头生成只读说明注释（TOML 注释，不参与解析）：声明本文件记录当前已生成的应用与已安装组件，未登记的组件尚未安装，`docs/` 描述完整目标形态，组件相关目录、配置与规则仅在对应组件安装后适用，并列出查看现状的命令。

## 结构

```toml
schema = 1

[project]
name = "xianke"
layout = "../xianke/layout"   # 本地路径相对项目根；git URL 原样；内建为 "builtin"
# ref = "main"                # 仅 git URL
# commit = "..."              # 仅 git URL，解析后记录

[[app]]
name = "fulfillment"
layer = "service"
port = 9004
image = "layout/fulfillment"

[[app.component]]
name = "postgres"
source = "embedded"
```

- `project`：`name`、`layout`，可选 `ref` / `commit`（仅 git URL layout）。
- `app`：`name`、`layer`、`port`、`image`。
- `app.component`：`name`、`source`；v1 只写 `source = "embedded"`。`ref` / `commit` 仅为外部组件协议保留，当前版本不写入；解析器要求 TOML 只含已知 key。
- `layer` 取值：`service`、`admin`、`interface`。`admin` 与 `service` 除目录与层名外行为完全一致，`project init` 默认端口同为 9000。

## 不记录的内容

- `module`：`go.mod` 是权威。
- `env_prefix`：由 name 派生。
- 时间戳。
- 组件版本与依赖版本：以 `go.mod` / `mise.toml` 为准。
- 中间件安装状态：`recovery` / `validation` 是核心固定项，其他中间件由组件安装；组件记录在 `app.component` 中，不单独记录中间件。

## 写入时机与缺失处理

- `project new` 成功后写项目元数据；`app new` / `app component add` 成功后追加或更新；失败回滚，元数据最后写。
- `project new` 排除 layout 自带的 `kratos-kit.toml`，始终写自己的一份。
- 除 `project new` 与 `project init` 外，读写 app 的命令（`app new`、`app list`、`app component`、`gen data`、`gen proto`、`gen api`）在元数据缺失时报错并提示先运行 `project init`；这些命令不自动创建元数据。
- `app list --check` 的漂移定义见 [app.md](app.md)。
