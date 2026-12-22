# 蓝图（blueprint）实现规格

蓝图是消费者拥有的结构化项目声明，默认文件名 `blueprint.toml`（项目根，可选）。它记录应用清单、依赖关系、前端、外部系统、职责、数据所有权与 ADR 引用，供 `project new --preset --blueprint` 编排生成与显式 `docs render` 使用。kit 只读取和校验蓝图，不生成、不修改、不复制、不删除蓝图文件；消费者（人或 agent）维护内容。

没有蓝图时逐条命令流程（`app new` / `app component add` / `gen *`）仍然有效，元数据继续累积结构事实；架构图中的显式依赖边、前端与外部系统只在 blueprint 声明后存在，其他位置以 `TODO` 标记未知。

## 文件 schema

```toml
schema = 1
preset = "default"                       # 必填；内建名称、本地路径或 git URL
preset_ref = "main"                      # 可选；仅 preset 为 git URL 时合法

[[app]]
name = "fulfillment"                     # 必填；^[a-z][a-z0-9-]*$，全局唯一
layer = "service"                        # 必填；service / admin / interface
port = 9004                              # 可选；缺省取 preset 对应 profile port
components = ["postgres", "sqlc", "rocketmq"] # 可选；缺省取 profile components；[] 表示不装
depends_on = ["inventory"]               # 可选；出站应用名（见依赖规则）；缺省=未知，[]=已声明无
external_deps = ["erp"]                  # 可选；引用 [[external_system]].name
responsibility = "履约与库存扣减"          # 可选；缺省渲染为 TODO
data_ownership = ["fulfillment.stores"]  # 可选；应用拥有的数据主题；缺省按全局表 TODO
adrs = ["0001", "0004"]                  # 可选；ADR 引用（ID 或 ID-片段）

[[frontend]]
name = "staff-web"                       # 必填；全局唯一（与 app 共享名字空间）
framework = "react"                      # 必填；^[a-z][a-z0-9-]*$（如 react/vue/flutter）
kind = "web"                             # 必填；web / mobile / desktop
depends_on = ["staff"]                   # 可选；只引用 interface 应用；缺省=未知，[]=无
responsibility = "运营后台"                # 可选
adrs = []                                # 可选

[[external_system]]
name = "erp"                             # 必填；全局唯一（与 app/frontend 共享名字空间）
kind = "http"                            # 必填；grpc / http / mq / database / other
description = "ERP 订单接口"              # 可选

[[data_ownership]]
subject = "fulfillment.stores"           # 必填；唯一非空字符串
owner = "fulfillment"                    # 必填；必须引用已声明 app 名
description = "门店主数据"                 # 可选

[policies]                               # 可选；覆盖 preset 已有 policy key
"api.page.default_size" = 10
```

> 上例中 `[[app]].policies` 不是合法字段；应用级策略覆盖统一写在顶层 `[policies]`。表单字段固定为上述列表，未知 key 报错。

### 字段默认与缺省语义

- `schema = 1` 必填且唯一支持；未知顶层/表内 key、错误类型、重复表字段报错。
- `preset` 必填；参考形式见 [preset.md](preset.md)。`preset_ref` 仅在 `preset` 是 git URL 时允许，其他情况下出现报错。`project new --preset` 与蓝图 `preset` 同时给出时必须解析到同一预设来源，否则报错（不做隐式覆盖）。
- `app.port` 缺省取解析后 preset 对应层 `profiles.<layer>.port`（再缺省按层 9000/8080）。显式端口必须是 `1..65535` 的整数。**所有 app（跨 service/admin/interface）端口必须全局唯一**，冲突在任何写入前报错。
- `app.components` 缺省取 preset 对应层 `profiles.<layer>.components`；显式 `[]` 表示不装组件。列表去重后校验：每个组件必须在组件目录中存在、允许该层；依赖闭包由组件目录 DAG 解析器计算（权威仍是组件目录，蓝图不重复 `requires` 声明），闭包出现循环报错。`components` 中出现重复项报错。
- `app.depends_on`：
  - 只能由 `interface` 应用出站到 `service` / `admin` 应用；`service`/`admin` 的 `depends_on` 必须为空（`[]` 或缺省）；目标必须存在，不能自依赖或成环。
  - 缺省（字段未出现）表示“调用关系未知”，渲染为 `TODO`，不画边；显式 `[]` 表示“已声明无出站依赖”，渲染为“无”，不画边。
  - 同一列表重复项、悬空引用、跨层非法边报错。
- `app.external_deps`：只能引用已声明的 `[[external_system]].name`；重复项报错；缺省空。
- `app.responsibility`、`frontend.responsibility`、`external_system.description`、`data_ownership.description`：可选字符串；不提供时文档渲染为 `TODO: 职责未在 blueprint 声明` 等，不猜测。
- `app.data_ownership`：可选非空字符串列表（无重复），写入应用归属数据主题；顶层 `[[data_ownership]]` 提供结构化归属。两者都缺失时文档渲染 `TODO: 数据所有权未在 blueprint 声明`；若顶层条目存在则以其为准，应用字段用于没有顶层条目的简述。`subject` 唯一性规则：顶层 `[[data_ownership]]` 之间唯一；每个应用的 `data_ownership` 列表内唯一；不同应用不得声明同一 subject；应用列表中的 subject 可以与顶层条目重合，但仅当该顶层条目的 `owner` 是同一应用时合法（用于补充结构化描述），被其他应用拥有的顶层 subject 视为重复（`duplicate_name`）。`owner` 必须指向已声明 app。
- `frontend`：`framework` 与 `kind` 必填；前端本阶段不生成代码，只进入架构图与契约消费关系。`frontend.name` 与 app、external_system 共享全局唯一名字空间。`frontend.depends_on` 只能引用 `interface` 应用；缺省为未知（TODO），`[]` 为无；悬空/非法层/循环（前端之间无依赖字段，不构成环）报错。
- `external_system.kind` 枚举 `grpc` / `http` / `mq` / `database` / `other`。
- `adrs`（app/frontend 可选）：字符串列表；合法形式为 4 位数字或 `<4 位数字>-<slug>`。校验要求目标 ADR 文件存在于 ADR 目录（`docs/adr/<id>*.md`）；目录缺失或找不到目标报 `dangling_reference`。重复引用报错。
- 策略覆盖：顶层 `[policies]` 的 key 必须已存在于解析后的 preset `policies`，类型必须一致；覆盖仅用于文档渲染与规则包取值，不修改项目配置。未知 key 或类型不匹配报错。
- ADR 引用、组件、策略等跨对象校验在任何写入前执行。

## 校验规则汇总

实现必须一次收集所有独立错误（按字段路径稳定排序）并统一失败；校验顺序不改变错误集合：

1. 语法/schema/未知 key/类型/必填字段。
2. 名称规则与全局唯一（app、frontend、external_system 共享名字空间；data_ownership.subject 按上述顶层/应用/跨应用规则唯一）；重复项。
3. preset 解析（含继承/外部来源）及 `preset_ref` 合法性；`[policies]` key/类型与 preset 兼容。
4. 应用层合法；端口范围与全局端口唯一；组件存在、允许层、重复与 DAG 闭包无环。
5. 依赖：app `depends_on` 目标存在、方向合法、无自依赖与环；`external_deps` 引用存在；frontend `depends_on` 只指向 interface 且存在。
6. `data_ownership.owner` 指向 app；`adrs` 引用存在（按 ADR 目录）或报错。
7. 目标上下文检查由 `project new` / `docs render` 做：例如 `docs render` 中蓝图应用必须已在元数据登记且层/端口一致；`project new` 目标目录状态见 [project.md](project.md)。

## 命令

```text
kratos-kit blueprint validate [<path>] [--preset <ref>] [--preset-ref <ref>] [--adr-dir <dir>] [--json]
kratos-kit blueprint plan [<path>] [--preset <ref>] [--preset-ref <ref>] [--adr-dir <dir>] [--project <dir>] [--json]
```

- `<path>` 缺省为当前目录 `blueprint.toml`（若当前在项目中，可按项目根查找）；文件不存在报 `blueprint_not_found`。
- `--preset` 覆盖/确认蓝图中的 preset；若与蓝图 `preset` 解析结果不同报错。蓝图未写 preset 或需要覆盖时可用该参数；`--preset-ref` 规则同 preset。
- `--adr-dir` 指定 ADR 解析目录；缺省为 `<blueprint 所在目录>/docs/adr`，若在项目内也接受项目根 `docs/adr`（以项目根优先）。`project new` 的 ADR 解析目录固定为目标项目 `<dir>/docs/adr`（见 project.md 预置输入规则）。
- 所有读取与解析都不写文件；不修改蓝图、ADR 文件，不写元数据。

### `blueprint validate`

- 按上述规则校验；成功退出 0。人类输出一行摘要（path、preset、应用/前端/外部系统数量、激活规则包）。
- `--json` 成功对象：

```json
{
  "ok": true,
  "path": "blueprint.toml",
  "preset": {"name": "default", "source": {"kind": "builtin", "value": "default"}},
  "packs": ["service-data", "messaging", "interface-client", "api-policies"],
  "apps": [{"name": "fulfillment", "layer": "service", "port": 9004, "components": ["postgres", "sqlc", "rocketmq"]}],
  "frontends": 1,
  "external_systems": 1,
  "warnings": []
}
```

- `--json` 失败对象：

```json
{
  "ok": false,
  "path": "blueprint.toml",
  "errors": [
    {"path": "app[1].port", "code": "port_conflict", "message": "port 9004 已被应用 fulfillment 使用"}
  ]
}
```

- 错误码至少包含：`schema_invalid`、`unknown_field`、`duplicate_name`、`invalid_layer`、`unknown_component`、`component_layer_mismatch`、`dependency_cycle`、`dangling_reference`、`port_conflict`、`invalid_adr_reference`、`invalid_policy_override`、`preset_not_found`、`invalid_preset`。

### `blueprint plan`

- 先执行与 `validate` 相同的完整校验；再把蓝图展开为确定性步骤计划。若给出 `--project <dir>` 或当前目录向上找到 `kratos-kit.toml`，则读取项目元数据计算各步骤状态（`pending` / `satisfied`），用于预览已有项目继续执行；没有项目上下文时所有步骤为 `pending`，用于新建项目预览。
- 计划只包含已有原子能力，不重复生成逻辑：应用创建（`app new`）、组件安装（`app component add`，按组件目录 DAG 解析闭包并以稳定的拓扑序排列）、初始文档渲染（`docs render`）。蓝图不声明表/迁移/proto，因此不包含 `gen data` / `gen proto` / `gen api` 步骤；这些仍是创建后的显式命令。
- 步骤按固定顺序：先按 `layer/service`→`layer/admin`→`layer/interface` 再按名称排序创建应用；随后按应用同序、每个应用内按组件 DAG 拓扑序安装组件；最后 `docs render`（初始渲染目标文件列表）。步骤 ID 使用 `app:<name>`、`components:<name>`、`docs:render`。
- 人类输出逐行步骤 `ID`、`KIND`、状态与摘要；`--json` 对象：

```json
{
  "ok": true,
  "blueprint": "blueprint.toml",
  "preset": {"name": "default", "source": {"kind": "builtin", "value": "default"}},
  "project": {"dir": ".", "exists": false},
  "packs": ["service-data", "messaging", "interface-client", "api-policies"],
  "steps": [
    {"id": "app:fulfillment", "kind": "app_new", "app": "fulfillment", "layer": "service", "port": 9004, "components": ["postgres", "sqlc", "rocketmq"], "status": "pending"},
    {"id": "components:fulfillment", "kind": "component_add", "app": "fulfillment", "components": ["postgres", "sqlc", "rocketmq"], "status": "pending"},
    {"id": "docs:render", "kind": "docs_render", "files": ["AGENTS.md", "docs/spec/architecture.md"], "status": "pending"}
  ],
  "warnings": []
}
```

- 失败时与 `validate` 一样输出错误对象、非零退出，不打印部分计划。

## 与 meta/文档渲染/编排的关系

- `project new --preset --blueprint`：蓝图是输入；`--dry-run` 输出与 `blueprint plan` 一致的步骤计划（含 skeleton 创建步骤），不写文件；完整行为与失败/恢复语义见 [project.md](project.md)。
- `project new` 若目标目录已存在 `blueprint.toml`，使用者无需重复复制；kit 只读它，不复制、不重写。若蓝图位于目标目录之外，kit 同样只读，不将其复制进项目；如需保留声明由消费者自行放入项目根。
- `docs render`：以元数据作为已生成结构的事实的权威（应用/层/端口/已安装组件）；蓝图提供关系、职责、前端、外部系统、数据归属、策略覆盖与 ADR 引用。蓝图中的 app 若与元数据不一致（缺登记、层或端口不同）报错；元数据中的 app 未出现在蓝图时仍渲染，缺失信息用 `TODO` 标记。详见 [docs-render.md](docs-render.md)。
- 本轮不生成前端代码；蓝图中的 `frontend` 只参与文档、架构图与契约消费关系。

## 校验与计划细节

- `preset` 在 schema 中是必填字段，但命令允许用 `--preset` 在蓝图未写（或省略）`preset` 时提供预设。蓝图与命令同时给出 preset 时必须解析到同一来源（builtin 名称、本地目录 canonical 路径或 git URL + ref + commit 一致），否则报 `invalid_preset`；两者都缺失报 `schema_invalid`（path `preset`）。显式 `preset = ""` 且无 `--preset` 同样报错；`--preset-ref` 与蓝图 `preset_ref` 冲突时也报 `invalid_preset`。
- 已知 preset 解析错误（`preset_not_found` / `invalid_preset`）按字段路径 `preset`（`preset_ref` 参数错误按 `preset_ref`）汇总进蓝图错误列表。
- 蓝图未声明任何 `[[app]]` 时，沿用解析后的 preset `apps` 作为有效应用清单（应用层、端口、组件、`depends_on` 已按 preset profile 解析）；蓝图一旦声明 `[[app]]`，其应用清单完全替换 preset `apps`。`data_ownership.owner` 等引用都针对有效应用清单。
- 应用的 `components` 校验与输出：缺省取 preset profile 的组件列表，显式 `[]` 表示不装；`blueprint validate` 的 `apps[].components` 与 `plan` 的 `app_new` 步骤显示解析后的组件声明列表（按声明/profile 顺序），`component_add` 步骤的 `components` 是组件目录 DAG 闭包的稳定拓扑序。闭包为空的 app 不生成 `component_add` 步骤。
- `blueprint plan` 步骤顺序固定为：先全部 `app_new` 步骤（`service` → `admin` → `interface`，同层按名称），再按相同应用顺序输出 `component_add` 步骤，最后 `docs:render`。`docs_render.files` 使用 `internal/docs.ManagedPaths`（[docs-render.md](docs-render.md) 的受管输出集合，含规则索引 `docs/agents/rules/README.md` 与当前计划激活规则包的 `docs/agents/rules/packs/<pack>.md`，按路径排序）。
- 项目上下文：显式 `--project <dir>` 只看 `<dir>/kratos-kit.toml`；否则从 cwd 向上查找最近 `kratos-kit.toml`。文件存在（`project.exists = true`）才读取元数据；缺失或没有上下文时 `project.exists = false`（无 `--project` 时 `dir = "."`）且所有步骤 `pending`，包括显式 `--project` 指向尚未创建元数据的新项目目录。
- 步骤状态判定（仅读取元数据与文件存在性，不检查应用目录内部文件）：`app_new` 在该 name/layer/port 与元数据 app 完全一致时 `satisfied`；`component_add` 在元数据该 app 的已登记组件包含闭包全部组件名时 `satisfied`；`docs_render` 在元数据存在且受管输出文件全部存在时 `satisfied`。
- ADR 目录缺省选择：`--adr-dir` 优先；否则若发现项目根（`kratos-kit.toml`），优先使用存在的 `<project root>/docs/adr`，不存在时回退到存在的 `<blueprint dir>/docs/adr`；无项目根时使用 `<blueprint dir>/docs/adr`。ADR 引用格式非法报 `invalid_adr_reference`，格式合法但目录/文件缺失报 `dangling_reference`。
- `blueprint plan` 失败时与 `validate` 使用相同错误对象（顶层 `ok: false`、`path`、`errors`），不输出部分计划；所有命令只读，不写文件或元数据。

## 文档渲染上下文校验

- `docs_render.files` 使用 `internal/docs.ManagedPaths`，包含固定基础受管输出（含 `docs/agents/rules/README.md`）与当前计划激活规则包的 `docs/agents/rules/packs/<pack>.md` 路径（按路径排序；激活包源与渲染规则见 [rule-packs.md](rule-packs.md) 与本文件计划激活集合）。
- `docs render` 的目标上下文校验：蓝图应用未在元数据登记或 `layer` / `port` 与元数据不一致时在任何写入前失败，错误码 `invalid_blueprint`，`details[].code = metadata_mismatch`；元数据中多出但蓝图未声明的应用仍渲染并以固定 TODO 标记缺失信息；组件始终以元数据已安装记录为准。
