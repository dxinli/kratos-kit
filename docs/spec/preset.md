# 预设（preset）实现规格

预设是 kit 侧（内建）或外部可复用的声明式组合输入，描述推荐的应用层 profile、默认组件与端口、策略默认值、额外能力规则包、可选 preset 应用与文档模板引用。预设是生产输入：不复制、不落盘到消费者项目，只在解析、校验、计划与渲染时读取；新增或修改预设不修改 layout 核心文档。

## 文件与来源

- 一个预设是一个目录，至少包含 `preset.toml`；可选的文档模板文件（如 `docs/architecture.md.tmpl`）路径相对预设目录。
- 引用形式：
  - 内建名称：`default`、`minimal`。仅当引用不含路径分隔符、不以 `.` 开头且不是绝对路径时按内建名称解释；本地目录 `default` 必须写成 `./default`（或相对/绝对路径）以消除歧义。
  - 外部本地目录路径：包含 `preset.toml` 的目录；相对路径按当前工作目录解析为绝对路径。元数据记录相对项目根、正斜杠路径。
  - 外部 git URL：与 layout 相同的 URL 规则（`https://`、`ssh://`、`git@host:path` 等）；克隆到临时目录解析后删除。`--preset-ref` 仅对 git URL 合法，解析后的 commit 写入元数据；本地路径或内建名称传 `--preset-ref` 报错。
- 内建预设源位于 kit 内嵌资源（不在 `layout/`）：`default` 与 `minimal` 两份目录；`layout/` 不携带 preset。
- 预设目录不得引用预设目录之外的文件（`doc_template`、`extends` 本地路径经校验不得逃逸）；不执行任意代码、不解析模板中的 Go 代码。

## `preset.toml` schema

```toml
schema = 1
name = "default"                 # 必填，^[a-z][a-z0-9-]*$
description = "推荐组合"          # 根预设必填；声明 extends 的子预设可省略以继承父预设，非空单行字符串
extends = "minimal"              # 可选；继承引用（名称、本地相对路径或 git URL）
doc_template = "docs/architecture.md.tmpl" # 可选；相对预设目录的模板路径
extra_packs = ["api-policies"]   # 可选；显式激活的规则包（不含 core）

[profiles.service]               # 可选；键为 service / admin / interface
port = 9000                      # 可选，默认 9000（service/admin）或 8080（interface）
components = ["postgres", "sqlc", "rocketmq"] # 可选；默认 []（不自动带组件）

[profiles.admin]
port = 9000
components = ["postgres", "sqlc", "rocketmq"]

[profiles.interface]
port = 8080
components = ["redis", "grpc-client", "client-contract"]

[policies]                       # 可选；扁平 key/value，值仅 string / int / bool
"api.page.default_size" = 20
"api.page.max_size" = 100
"api.export.sync_max_rows" = 50000
"api.idempotency.ttl" = "24h"
"api.batch.max_items" = 200
"api.upload.temp_ttl" = "24h"

[[apps]]                         # 可选；无 blueprint 时使用的预设应用条目
name = "fulfillment"
layer = "service"
port = 9004                      # 可选，缺省取对应 profile port
components = ["postgres", "sqlc"] # 可选，缺省取 profile components；[] 表示无
depends_on = []                  # 可选
responsibility = "履约与库存"     # 可选
```

字段规则：

- `schema = 1` 是唯一支持版本；未知顶层/表内 key、未知值类型一律报错。
- `description`：根预设（未声明 `extends`）必填，非空单行字符串；声明 `extends` 的子预设可省略该字段以继承父预设，显式给出（包括空值或含换行）时仍按根预设规则校验并覆盖父值。
- `profiles` 只允许 `service`、`admin`、`interface` 三个键（与 `app new` 当前支持层一致）；未知层报错。`port` 范围为 `1..65535`。`components` 中的名字必须在**组件目录**中存在且允许该层；不要求 preset 重复写传递依赖（`requires` 的 DAG 解析由组件目录/`app component add` 负责）。
- `extra_packs` 取值必须是已知能力规则包名（`service-data`、`messaging`、`interface-client`、`api-policies`）；不允许 `core`；重复项报错。
- `policies` 键格式 `"<domain>.<snake_case>"`（`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9_]*)+$`，首段可含连字符，后续段用下划线，允许多段点分但至少两段）；值只能是字符串、整数或布尔值，不允许嵌套表/数组。`policies` 是文档渲染与规则包引用的默认值，不写入项目配置文件、不改变代码生成行为；蓝图的 `[policies]` 可覆盖预设已有 key。
- `apps` 条目：`name` 不可与 profile 键冲突，符合应用名规则 `^[a-z][a-z0-9-]*$`；`layer` 必须是三层之一；`components` 按层校验；`depends_on` 引用同一 preset `apps` 中的应用名（蓝图中应用清单完全替换 preset `apps`），缺省（未写）表示调用关系未知、文档渲染为 TODO，显式 `[]` 表示已声明无出站依赖；`responsibility` 缺省渲染为 TODO。preset `apps` 不包含 `adrs`、`external_deps`、`data_ownership` 等消费者专有字段。
- `doc_template` 必须是预设目录内的常规文件（不得 `..` 逃逸或符号链接逃逸），否则报错；缺省使用 kit 内置的架构文档模板。模板只能使用渲染数据模型中的白名单变量，不能读取预设源路径或环境。
- `extends` 解析规则见下；循环继承、未知父预设、父预设校验失败都报错。

### 内建预设

- `default`：推荐组合。
  - `profiles.service` / `profiles.admin`：`port = 9000`，`components = ["postgres", "sqlc", "rocketmq"]`。
  - `profiles.interface`：`port = 8080`，`components = ["redis", "grpc-client", "client-contract"]`。
  - `extra_packs = ["api-policies"]`。
  - `policies` 包含上例 `api.page.default_size = 20`、`api.page.max_size = 100`、`api.export.sync_max_rows = 50000`、`api.idempotency.ttl = "24h"`、`api.batch.max_items = 200`、`api.upload.temp_ttl = "24h"`。
  - `apps` 为空：默认预设不隐式命名应用，应用清单来自 blueprint；无 blueprint 时生成空骨架项目。
  - `doc_template` 缺省使用 kit 内置模板。
- `minimal`：仅骨架。`profiles` 的三层端口保持默认（service/admin 9000、interface 8080），`components = []`，无 `extra_packs`、无 `policies`、无 `apps`。激活规则只有核心规则。
- 自定义默认：`profiles.<layer>.components` 缺省为空列表；`port` 缺省按层 9000/8080；`extra_packs` 缺省空；`policies` 缺省空；`apps` 缺省空；`doc_template` 缺省内置模板。实现必须与这些默认一致。

### 继承与合并

`extends` 解析为父预设后，子预设按“字段覆盖、策略合并、包集合合并”规则生成最终预设：

1. 先递归解析父预设（同样校验 schema/name/路径/循环）；最大继承深度 8，超限、循环或父校验失败报错。
2. `description`、`doc_template`：子显式给出即覆盖父；子省略时继承父（因此声明 `extends` 的子预设可以省略 `description`）。
3. `profiles`：按层合并。子声明某层的 `port` 或 `components` 时覆盖父对应字段；声明 `profiles.<layer>` 时缺省字段继承父层值。子显式 `components = []` 表示清空父列表（解析器需区分缺省与空列表）。
4. `policies`：按 key 覆盖；不同 key 保留父值；类型以子为准，若覆盖值与父类型不同报错。
5. `extra_packs`：父子并集，去重；输出按规则包规范顺序（`service-data`、`messaging`、`interface-client`、`api-policies`）排序。
6. `apps`：子声明非空 `apps` 时整体替换父；否则继承父。`name` 以最终引用名称为准（内建名称必须等于 manifest `name`；外部路径/git URL 使用 manifest `name`，但引用保留其来源）。父子 `name` 不必相同；重名校验以最终解析结果内部进行。
7. 继承解析结果在 `preset show --json` 中给出规范化的合并后 manifest 与 `extends_chain`；`extends` 字段保留直接父引用；`extends_chain` 为从直接父预设到根父预设的已解析预设名称列表（无继承时为 `[]`）。`extends` 的本地相对路径相对当前预设目录解析且不得逃逸；与内建名称同形（无分隔符、不以 `.` 开头、非绝对路径）时先按内建名称解析，内建不存在时再按目录内相对路径查找（如 `./base` 或 `base`）。

## 校验

- 加载时校验 TOML 语法、已知 key/类型、schema 版本、名称规则、路径逃逸、组件存在与层限制、规则包已知性、策略键/类型、文档模板路径、继承循环与深度。
- 预设不重复实现组件依赖解析：只校验组件名与层；需要闭包顺序时（blueprint plan、project new）调用与 `app component add` 相同的组件目录 DAG 解析器。
- 外部 git URL/本地路径预设与内建预设使用同一校验路径；错误信息稳定包含预设引用、文件与字段路径。
- `preset show` 与 `preset list` 只读：不写项目、不写元数据、不创建文件；外部 git URL 的克隆只落在临时目录并在退出前清理。

## 命令

```text
kratos-kit preset list [--json]
kratos-kit preset show <ref> [--preset-ref <ref>] [--json]
```

### `preset list`

- 列出内建预设（`default`、`minimal`），按名称排序；不扫描当前目录或全局缓存（外部预设用 `show` 显式查询）。
- 人类输出：`NAME`、`DESCRIPTION`、`EXTENDS` 列。
- `--json` 输出数组，元素字段：`name`、`description`、`source`（`{"kind":"builtin","value":"default"}`）、`extends`（缺省省略或 `null`）、`extra_packs`、`profiles`（简要 port/components）。

### `preset show <ref>`

- `<ref>` 可为内建名称、外部本地目录路径或 git URL；`--preset-ref` 仅 git URL 合法。
- 解析 `extends` 并合并；输出合并后的完整预设与来源信息。
- 人类输出按节打印：`Name`、`Description`、`Source`、`Extends`（及存在继承时的 `Extends chain`）、`Profiles`（每层端口与组件）、`Extra packs`、`Packs`、`Policies`、`Apps`、`Doc template`。
- `--json` 输出对象：

```json
{
  "name": "default",
  "description": "推荐组合",
  "source": {"kind": "builtin", "value": "default"},
  "extends": null,
  "extends_chain": [],
  "profiles": {
    "service": {"port": 9000, "components": ["postgres", "sqlc", "rocketmq"]},
    "admin": {"port": 9000, "components": ["postgres", "sqlc", "rocketmq"]},
    "interface": {"port": 8080, "components": ["redis", "grpc-client", "client-contract"]}
  },
  "apps": [],
  "extra_packs": ["api-policies"],
  "policies": {"api.page.default_size": 20},
  "doc_template": null,
  "packs": ["service-data", "messaging", "interface-client", "api-policies"]
}
```

- 其中 `packs` 为按 profile 组件与层推导的潜在激活规则包与 `extra_packs` 的并集，按规范顺序排序，供 agent 查询选项；实际项目激活仍以已安装组件/应用层与 preset 的 `extra_packs` 为准（见 [rule-packs.md](rule-packs.md)）。潜在层取自声明了非空 `components` 的 profile 层与 preset `apps` 的层，因此仅空组件的 `minimal` 预设 `packs` 为空。
- 外部本地路径的 `source` 为 `{"kind":"path","value":"<路径>"}`，`value` 为按当前工作目录解析后的绝对路径；git URL 为 `{"kind":"git","value":"<url>","ref":"<ref>","commit":"<commit>"}`，`ref` 为传入的 `--preset-ref`（未指定时为空字符串），`commit` 为解析后的提交。
- 失败时非零退出；`--json` 输出错误对象（统一契约见 [skill-agent.md](skill-agent.md)），不创建任何文件。

## 与项目元数据的关系

- `project new --preset` 成功后把解析到的根预设来源写入 `kratos-kit.toml` 可选字段（builtin 名称，或外部路径/git URL + ref + commit），不记录继承链与合并后的全部内容；详见 [metadata.md](metadata.md)。
- `project init` 不探测、不写入 preset；旧项目无 preset 字段继续工作。
- 预设内容变更不会自动改写已有项目文档；消费者显式运行 `docs render` 生效。
## 文档模板细节

- `doc_template` 可用的数据模型字段与安全函数白名单见 [docs-render.md](docs-render.md)「渲染细节」；模板执行使用 `missingkey=error`，输出自动加所有权头，读取/解析/执行失败报 `invalid_doc_template`。展示的 `doc_template` 字段与渲染后的文档内容不包含具体 preset 名称或来源。
