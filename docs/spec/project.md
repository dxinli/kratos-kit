# project 命令与内建 layout

## 内建 layout

- 位于 kratos-kit 仓库根 `layout/`，保留自己的 `go.mod` 作为独立嵌套 module。
- kit 把它的快照通过 `go:embed` 编进二进制（`internal/layout/builtin.tar.gz`）；`layout/` 变更后运行 `go generate ./internal/layout` 更新快照。
- 内建 layout 只保留**项目骨架与核心文档/核心规则**：工程骨架（Makefile、脚本、buf 配置、CI、工具配置、目录 README、通用 dev compose 入口等）与核心文档/规则（`docs/spec/architecture.md`、`docs/spec/project-management.md`、核心规则 `coding.md`/`engineering.md`/`adr.md`、ADR README/模板、`GLOSSARY.md`、静态 `AGENTS.md` 核心路由（指向规则索引 `docs/agents/rules/README.md`））。
- layout 不携带 preset、能力规则包源、组件目录/组件工具、组件生成配置或客户端契约包（如 `buf.gen.client.yaml`、`clients/packages/types`）、应用骨架模板、参考应用、`api/` 契约或生成 TS；不包含默认 PG/Redis/MQ 拓扑图、条件数据/下游/鉴权/追踪描述、sqlc/迁移条件描述、模板/kit 分工叙述或组件专属术语。能力规则与规则包源位于 kit 侧内嵌资源，不进入 `layout/`。
- 项目输出中 `api/`、`app/` 只保留 README 目录说明，`deploy/compose/services/` 为空目录；layout 只保留通用 dev compose、`script/gen.d` 与 `script/setup.d` 调度入口，具体本地依赖服务/默认 env/钩子/生成配置/组件依赖由已安装组件写入 `deploy/compose/dev/`、`script/gen.d/`、`script/setup.d/` 与其 `gen.files`。
- 核心文档/规则的源在 layout；`project new` 的初始文档渲染产出完成态消费者文档，最终项目不保留模板槽位标记（见 [docs-render.md](docs-render.md)）。

## `project new`

### 输入

```text
kratos-kit project new <dir>
  [--layout <path|url>] [--ref <ref>]
  --module <path> [--name <project>] [--env-prefix <PREFIX>]
  [--preset <name|path|url>] [--preset-ref <ref>]
  [--blueprint <path>] [--adr-dir <dir>]
  [--dry-run] [--resume] [--json]
```

- `--layout`（可选；缺省用内建 layout，显式给本地路径或 git URL 时覆盖；本地路径传 `--ref` 报错）。
- `--ref`：仅用于外部 git URL layout；内建 layout 或本地路径传 `--ref` 报错。
- `--module`（必填）；`--name`（默认目标目录名）；`--env-prefix`（默认 name 大写、`-` 改为 `_`）。
- `--preset`（可选）：内建预设名（`default`/`minimal`）、包含 `preset.toml` 的外部本地目录路径或 git URL；`--preset-ref` 仅用于外部 git URL 预设。预设解析与校验见 [preset.md](preset.md)。未给 `--preset` 时若蓝图声明了 `preset`，使用蓝图引用；两者都给出时必须解析到同一预设来源，冲突报错。
- `--blueprint <path>`（可选）：消费者拥有的蓝图文件路径；只读，不复制/修改/删除。未给 `--blueprint` 且 `<dir>/blueprint.toml` 存在时使用它；都没有则无蓝图。蓝图为空（无预设、无蓝图、无预设应用）时仍走基础骨架流程。没有 `--preset` 但有蓝图时，preset 取蓝图引用。
- `--adr-dir <dir>`（可选）：蓝图 ADR 引用校验目录；`project new` 缺省为 `<dir>/docs/adr`。蓝图引用的 ADR 必须在该目录可解析；若 ADR 需要保留在项目中，目标目录需预置或由消费者随后放入（kit 不复制/生成 ADR）。
- `--dry-run`：完整解析与校验（含预设/蓝图/依赖/端口/目标状态/工具预检），输出与 `blueprint plan` 一致的完整步骤计划（含 skeleton 步骤）与文档/Pack 计划；不写任何文件、不写元数据、不改变目标目录。`--json` 输出计划。
- `--resume`：仅用于从同一输入继续上次部分失败的 `project new`（见“失败与恢复”），要求目标目录已有匹配的 `kratos-kit.toml`；与普通新建不同，允许非空目标。
- 目标目录状态：
  - 普通新建：目标目录必须不存在、为空或只含 `.git`；**例外**：使用 `--preset`/`--blueprint` 时允许目标目录仅额外含有消费者拥有的预置输入 `blueprint.toml` 与 `docs/adr/*.md`（只允许为这些路径所需的 `docs/`、`docs/adr/` 目录，不得有其它文件/目录）。kit 不修改、不删除这些预置文件；它们在校验时作为蓝图/ADR 来源并在后续保留。其它非空内容失败（`project_not_empty`）。
  - 不自动 `git init`；不自动执行 `make setup` / `make gen`。

### 输出与排除

- 复制 layout 的 tracked 文件（内建 layout 复制其全部模板文件），并改写模块路径、项目名、环境前缀；写 `kratos-kit.toml`。
- 排除：`.git`、`_output`、`.tmp`；`app/**`、`api/**`（保留 `README.md` 目录说明，其余排除；无文件时生成空目录）；`deploy/compose/services/**`（生成空目录）；`tools/kratos-kit/templates/**`；layout 自带的 `kratos-kit.toml`；`*.pb.go`、`clients/packages/types/src/gen/**`、`docs/openapi/openapi.yaml`。
- layout 路径记录规则：内建写 `layout = "builtin"` 且不写 `ref` / `commit`；外部本地路径存相对项目根、正斜杠；git URL 存 URL + `ref` + 解析后的 `commit`。
- preset 来源记录：解析并校验根预设；`--preset`/蓝图 preset 的内建名称、本地路径或 git URL + `preset_ref`/`preset_commit` 按 [metadata.md](metadata.md) 写入项目元数据（仅当使用了 preset 时写入；无 preset 不写字段）。外部 preset 源码不进入项目。
- 初始文档渲染：创建阶段最后调用与 `docs render` 相同的渲染器（初始创建模式）：受管渲染输出写入完成态文档（含所有权头、激活规则包、规则索引、`AGENTS.md` 核心路由、Mermaid 架构图），不留槽位标记；目标目录预置的 `blueprint.toml`、`docs/adr/*.md` 与其它消费者文件不被覆盖/删除（若预置了 `docs/adr/README.md` 等冲突文件，默认跳过并保留）。无 preset 时激活规则仅核心规则，文档按骨架事实渲染（无应用/关系为 TODO/空）；有 preset 时按 preset + 元数据 + 蓝图/预设应用渲染（无蓝图时 preset 应用的职责与已声明 `depends_on` 作为关系意图渲染）。文档所有权与缺省语义见 [docs-render.md](docs-render.md)。

### 编排步骤（有 preset/blueprint 时展开）

`project new --preset --blueprint` 展开为既有原子命令的确定性步骤，不复制生成逻辑：

1. **Preflight（无写入）**：解析 layout、preset（含继承/外部 git 拉取）、蓝图；校验全部字段、组件存在/层限制/DAG 闭包无环、依赖方向与环、全局端口唯一、ADR 引用、目标目录状态、module/name/env 前缀、`buf`/`wire` 等所需工具预检；计算激活规则包与文档目标。任何错误在任何写入前失败并输出稳定错误对象。
2. **Skeleton**：复制 layout 骨架、改写、写初始元数据（project，含 preset 来源；应用列表为空）；原子快照与回滚。
3. **应用创建**：按 `service` → `admin` → `interface`、同层按名称排序，对每个 app 调用等价 `app new`（显式层、解析后的端口、默认 image prefix），成功后写元数据 app 条目；单步原子回滚。
4. **组件安装**：按应用同序，每个应用按组件目录 DAG 闭包的稳定拓扑序调用等价 `app component add <app> <components...>`；预设应用/蓝图 `components` 缺省已按层 profile 解析；幂等；单步原子回滚并成功后写元数据。
5. **初始文档渲染**：按 [docs-render.md](docs-render.md) 渲染完成态文档与激活规则包。
6. **完成**：输出摘要（应用、激活规则包、文档、下一步）；`--json` 结果对象（`project new` 成功/执行后，含 dry-run 计划；高亮契约）：

```json
{
  "ok": true,
  "dir": "/abs/path/xianke",
  "name": "xianke",
  "module": "example.com/xianke",
  "project": {"name": "xianke", "layout": "builtin", "preset": "default"},
  "preset": {"name": "default", "source": {"kind": "builtin", "value": "default"}},
  "blueprint": "blueprint.toml",
  "packs": ["service-data", "messaging", "interface-client", "api-policies"],
  "steps": [
    {"id": "skeleton", "kind": "skeleton", "status": "done"},
    {"id": "app:fulfillment", "kind": "app_new", "status": "done"}
  ],
  "docs": [{"path": "AGENTS.md", "action": "create"}],
  "warnings": []
}
```

`--dry-run --json` 返回 `ok: true` 与同一 `steps`（`status: "pending"`）及 `docs` 计划，不含实际写入；失败时统一返回 `ok: false` 错误对象与非零退出。

蓝图不声明表/迁移/proto，因此编排不含 `gen data` / `gen proto` / `gen api`；这些仍是创建后的显式命令。没有 preset 且没有蓝图时只执行 Skeleton + 初始文档渲染（核心规则/无应用文档），等价于既有骨架创建加完成态核心文档。

> 兼容性说明：legacy `project new`（无 preset/blueprint）的命令行参数与摘要输出语义保持不变；依据 [docs-render.md](docs-render.md) 的初始创建模式，新建项目同样写出完成态核心受管文档（无应用、关系为 TODO）并替换骨架中的 layout 文档副本。这是最终渲染规格对早期“legacy 不渲染文档”设想的显式取代；既有旧项目不受影响，升级后仍只有显式 `docs render` 才会写 `docs/`。

### 失败与恢复

- 每个步骤复用对应原子命令的快照、回滚、幂等与元数据最后写规则：步骤失败时该步骤恢复自身文件/元数据改动，之前已完成的步骤及其元数据保留（一致的已完成前缀）；停止后续步骤并非零退出。错误输出指出失败步骤 ID/原因与可执行恢复提示。
- 未应用的预置消费者文件不被回滚删除（它们是消费者输入）。
- `--resume`：使用与首次相同的 `<dir>`、`--module`、`--preset`、`--blueprint` 等输入；校验目标已有 `kratos-kit.toml` 且 project（name/module 由 go.mod 校验）与请求一致；重新解析蓝图/preset 并生成计划，已完成步骤标记 `satisfied` 并跳过（应用目录与元数据条目已存在且层/端口一致；组件已登记/安装齐全按幂等规则；文档已存在默认跳过并报告），只执行剩余步骤；每步仍原子并成功后写元数据。`--resume` 与 `--dry-run` 可组合以预览剩余步骤；与普通新建目标状态检查不同。无法匹配或存在结构冲突时失败并要求用户先修正，不自动删除文件。
- `--dry-run` 不做任何写入（包括不改变目标目录、不创建元数据）；外部预设/git 拉取仅使用临时目录并在结束清理。

### 预检、续跑与错误细节

- 预检失败在任何写入前返回；`--json` 失败对象 `error.code` 稳定区分：参数/布局输入 `invalid_input`、目标类型/位置 `invalid_target`、目标非空 `project_not_empty`、蓝图校验 `invalid_blueprint`（`error.details` 保留 `blueprint.ValidationError` 的 path/code/message）、预设解析/冲突 `invalid_preset` / `preset_not_found`、工具预检 `tool_preflight_failed`、续跑元数据缺失/损坏 `metadata_missing` / `metadata_invalid`、续跑结构冲突 `resume_conflict`、原子步骤失败 `step_failed`（`details[].path` 为失败步骤 ID，message 同时包含原因与可执行 `--resume` 命令）。
- 编排工具预检：新建项目在写盘前以 layout 源根（其 `go.mod`）执行一次 `ToolRunner.Preflight`；`--resume` 使用目标根；没有任何待执行的 app/component 步骤（如 `minimal` 仅骨架）时不调用工具预检。随后每个 app/component 原子步骤仍各自执行其原有预检。
- 初始文档计划的 `docs` 动作在骨架写入前计算：目标预置的受管路径（如 `docs/adr/README.md`）标记 `skip-existing` 且永不覆盖；其余标记 `create`，初始渲染器负责用完成态文档替换骨架中的 layout 文档副本。`--resume` 时按下方“初始文档渲染细节”的完成态判定计算 `docs:render` 与各文件动作。
- 续跑状态：`skeleton` 在元数据与项目输入匹配时 `satisfied`；`app_new` 要求元数据条目 name/layer/port 一致且应用目录存在；`component_add` 要求元数据登记齐闭包组件且组件文件、装配缝与 `go.mod` 依赖条目齐全（缺项且已登记时保持 `pending` 走幂等补齐；未登记但文件已存在时报 `resume_conflict` 并提示 `--adopt`，不自动删除）。元数据中多出的 app、层/端口不一致或布局/预设来源不一致均报 `resume_conflict`。
- 元数据 preset 来源：解析器只校验值形状与 ref/commit 合法性，不访问网络或外部路径；内建/本地不写 `preset_ref`/`preset_commit`，git URL 写 URL 与解析后的 `preset_ref`（传入时）/`preset_commit`。`--resume` 比较布局与预设来源的规范化记录。
- 骨架步骤失败回滚同样保留目标中预置的 `blueprint.toml` 与 `docs/adr/*.md`。

### 依赖基线与工具

- layout 的 `go.mod` 承载 Go 版本 / toolchain、项目级 `tool` 指令（`protoc-gen-go`、`protoc-gen-go-grpc`、`protoc-gen-go-http`、`wire`）及其固定版本，由 `project new` 随 `go.mod` 复制并改写 module，不携带应用运行库。
- Kratos 运行库 `github.com/go-kratos/kratos/v3` 与工具 `protoc-gen-go-http/v3` 的版本成对定义在 `internal/versions` 作为唯一版本源；`app new` 引用前者，`go generate ./internal/layout` 把后者同步进 `layout/go.mod` 的 require/tool 行并更新内建快照，一致性测试校验两者与 `layout/go.mod` 一致。
- 应用骨架与生成代码直接需要的运行库基线（Kratos v3、grpc、protobuf、protovalidate、genproto API、wire 等）随 `app new` 发布：`app new` 向项目 `go.mod` 补写缺失的 `require`（已有条目保留版本），生成后执行 `go mod tidy` 再运行 wire。
- 组件声明依赖由 `app component add` 写入；传递依赖由 `go mod tidy` 维护，不在 layout 中显式固定。

## `project init`

- 输入：可选的 `--layout` / `--ref`；未给 `--layout` 时记录内建 layout，此时传 `--ref` 报错。
- 项目根：从 cwd 向上最近的 `go.mod` 所在目录。
- 扫描 `app/service/*`、`app/admin/*`、`app/interface/*` 与各 `configs/config.yaml`，写 `kratos-kit.toml`。
- 端口：从 `configs/config.yaml` 的 `server.grpc.address` / `server.http.address` 取最后一段；缺失时 service / admin 用 9000、interface 用 8080。
- image：从 `deploy/compose/services/<name>.yml` 的 `image:` 取；缺失时用 `<module 最后一段>/<name>`（模块路径带 `/vN` 时取版本后缀前一段）。
- layout：显式给出外部 layout 时按 `project new` 相同规则解析并记录；未给时写 `layout = "builtin"`；`--ref` 只用于外部 git URL。
- 不记录 preset（不探测、不写 preset 字段；已有元数据 reconcile 时保留原字段）；不修改代码、不跑 buf / wire、不写文档。
- 组件先留空；用户之后用 `app component add --adopt` 登记已有安装。
- 元数据已存在时报错。
- `--reconcile`：仅用于元数据已存在的项目，补扫 `app/<layer>/*` 并追加缺失的 app 条目；保留 project 条目和已有 app/组件条目（含可选 preset 字段），不更新端口/image，不猜组件，不删除条目；与 `--layout` / `--ref` 互斥；没有缺失条目时不写文件；app 同名但层不同时报错。
### 初始文档渲染细节

- 初始文档渲染由共享 `internal/docs` 渲染器完成，与 `docs render` 共用内容合成：`project new`（含无 preset/blueprint 的 legacy 流程）在骨架/应用/组件之后写入完成态受管文档并替换骨架中的 layout 文档副本；目标预置的 `blueprint.toml`、`docs/adr/*.md` 与已存在受管路径按 `skip-existing` 保留（例如预置的 `docs/adr/README.md`）。legacy 流程保持原命令行参数与摘要输出语义，执行 Skeleton + 初始文档渲染（核心规则、无应用、TODO/空文档）。文档步骤先在内存完成全部渲染，写盘前快照受影响的文档路径，失败回滚且保留已完成的前述步骤。`docs` 计划动作与 `--resume` 判定使用 `internal/docs.ManagedPaths`（包含当前激活规则包路径）：`--resume` 时仅当全部受管文件存在且为完成态（首行带所有权头，或预置消费者 `docs/adr/*.md` 与 layout 源不同）才标记 `docs:render` 为 satisfied；骨架里的 layout 副本没有所有权头，视为未完成并标记 `create` 以由初始渲染器替换，缺失文件 `create`，已完成的消费者编辑文件 `skip-existing`。
- 旧项目显式启用 preset 与文档渲染的 opt-in 迁移步骤见 [migration.md](../migration.md)。
