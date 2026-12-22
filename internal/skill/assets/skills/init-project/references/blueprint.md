# blueprint 字段、示例与 TODO 语义

`blueprint.toml` 是**消费者拥有**的结构化项目声明，默认位于项目根（可选）。kit 只读取与校验，不生成、修改、复制或删除蓝图；init-project 根据用户确认的答案组装它并写入目标目录。完整校验规则与字段语义以实现规格为准，本文件供访谈与编写时参考。

## schema 字段

```toml
schema = 1
preset = "default"                       # 必填（命令行可用 --preset 提供/确认；两者必须解析为同一来源）
preset_ref = "main"                      # 可选；仅 preset 是 git URL 时合法

[[app]]
name = "fulfillment"                     # 必填；^[a-z][a-z0-9-]*$，全局唯一
layer = "service"                        # 必填；service / admin / interface
port = 9004                              # 可选；缺省取 preset profiles.<layer>.port（再缺省 9000/8080）
components = ["postgres", "sqlc"]        # 可选；缺省取 profile components；[] 表示不装
depends_on = ["inventory"]               # 可选；出站应用名；缺省=未知(TODO)，[]=已声明无
external_deps = ["erp"]                  # 可选；引用 [[external_system]].name
responsibility = "履约与库存扣减"          # 可选；缺省渲染 TODO
data_ownership = ["fulfillment.stores"]  # 可选；应用归属数据主题简述（顶层条目优先）
adrs = ["0001"]                          # 可选；ADR 引用（4 位 ID 或 <ID>-slug），必须存在于 ADR 目录

[[frontend]]
name = "staff-web"                       # 必填；与 app/external_system 全局唯一
framework = "react"                      # 必填；^[a-z][a-z0-9-]*$（如 react/vue/flutter）
kind = "web"                             # 必填；web / mobile / desktop
depends_on = ["staff"]                   # 可选；只能引用 interface 应用；缺省=未知，[]=无
responsibility = "运营后台"                # 可选
adrs = []                                # 可选

[[external_system]]
name = "erp"                             # 必填；全局唯一
kind = "http"                            # 必填；grpc / http / mq / database / other
description = "ERP 订单接口"              # 可选

[[data_ownership]]
subject = "fulfillment.stores"           # 必填；唯一非空字符串
owner = "fulfillment"                    # 必填；必须引用已声明 app 名
description = "门店主数据"                 # 可选

[policies]                               # 可选；只覆盖 preset 已有 policy key，类型必须一致
"api.page.default_size" = 10
```

`app` 内没有 `policies` 字段；应用级策略覆盖统一写在顶层 `[policies]`。未知顶层/表内 key、错误类型、重复字段都会报错。

## 缺省与 TODO 语义

- `schema = 1` 是唯一支持版本；`preset` 必填（或由 `--preset` 提供）；`preset_ref` 仅 git URL preset 合法。
- `app.port`：缺省取解析后 preset 对应层 `profiles.<layer>.port`；所有应用端口必须全局唯一，显式值范围 `1..65535`。
- `app.components`：缺省取 preset 对应 profile 的 `components`；显式 `components = []` 表示不装。组件必须在组件目录中存在且允许该层；依赖闭包由组件目录 DAG 解析，蓝图不重复写 `requires`；重复项报错。
- `app.depends_on`：只允许 `interface` → `service`/`admin`；`service`/`admin` 必须为空或缺省；不能自依赖、悬空或成环。
  - 缺省表示“调用关系未知”，文档渲染为 `TODO: 调用关系未在 blueprint 声明` 且不画边。
  - 显式 `depends_on = []` 表示“已声明无出站依赖”，文档写“无”，不画边也不标 TODO。
- `external_deps` 只能引用已声明 `[[external_system]].name`；缺省空。
- `responsibility` / `description` / `data_ownership` 未提供时文档渲染固定 TODO（如 `TODO: 职责未在 blueprint 声明`、`TODO: 数据所有权未在 blueprint 声明`），绝不猜测。
- 顶层 `[[data_ownership]]` 优先于应用级 `data_ownership` 简述；`subject` 唯一，`owner` 必须指向已声明 app。
- `frontend` 本阶段**不生成代码**，只进入文档、架构图与契约消费关系。`frontend.name` 与 app/external_system 共享全局唯一名字空间；`frontend.depends_on` 只能引用 `interface` 应用（缺省未知，`depends_on = []` 表示无）。
- `adrs` 合法形式为 4 位数字或 `<4 位数字>-<slug>`；校验要求 `docs/adr/<id>*.md` 存在，否则 `dangling_reference`；重复引用报错。
- `[policies]` 只能覆盖解析后 preset `policies` 已有的 key，且类型一致；未知 key 或类型不匹配报错。覆盖只影响文档渲染与规则包取值，不写项目配置。
- 蓝图未声明任何 `[[app]]` 时使用 preset 的 `apps`；一旦声明 `[[app]]` 就完全替换 preset `apps`。
- 蓝图声明的 app 在 `docs render` 时必须已在 `kratos-kit.toml` 登记且 layer/port 一致；组件以元数据实际安装为准。

## 校验与计划命令

```text
kratos-kit blueprint validate <target>/blueprint.toml --adr-dir <target>/docs/adr --json
kratos-kit blueprint plan <target>/blueprint.toml --json
kratos-kit blueprint plan <target>/blueprint.toml --project <target> --json
```

- `validate` 成功 JSON：`ok`、`path`、`preset`、`packs`、`apps`、`frontends`、`external_systems`、`warnings`。
- 失败 JSON：`ok: false`、`path`、`errors: [{path, code, message}]`；一次收集所有独立错误并稳定排序。错误码至少包含 `schema_invalid`、`unknown_field`、`duplicate_name`、`invalid_layer`、`unknown_component`、`component_layer_mismatch`、`dependency_cycle`、`dangling_reference`、`port_conflict`、`invalid_adr_reference`、`invalid_policy_override`、`preset_not_found`、`invalid_preset`。
- `plan` 校验规则与 `validate` 相同，并展开确定性步骤：`app:<name>`（`app_new`）、`components:<name>`（`component_add`）、`docs:render`；按 service → admin → interface 再按名称排序，组件按 DAG 稳定拓扑序；没有项目上下文时全部 `pending`。
- 两个命令都只读，不写蓝图、ADR、项目文件或元数据；失败不输出部分计划。蓝图不声明表/迁移/proto，`gen data` / `gen proto` / `gen api` 是创建后的显式命令。
