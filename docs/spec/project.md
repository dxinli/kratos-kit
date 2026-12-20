# project 命令与内建 layout

## 内建 layout

- 位于 kratos-kit 仓库根 `layout/`，保留自己的 `go.mod` 作为独立嵌套 module。
- kit 把它的快照通过 `go:embed` 编进二进制（`internal/layout/builtin.tar.gz`）；`layout/` 变更后运行 `go generate ./internal/layout` 更新快照。
- 内建 layout 只保留工程骨架与工具配置，不携带参考应用、`api/` 契约或生成 TS；不携带应用骨架模板、组件目录或组件所需工具。
- 项目输出中 `api/`、`app/` 只保留 README 目录说明，`deploy/compose/services/` 为空目录。

## `project new`

### 输入

- `--layout`（可选；缺省用内建 layout，显式给本地路径或 git URL 时覆盖；本地路径传 `--ref` 报错）。
- `--module`（必填）。
- `--name`（默认目标目录名）。
- `--env-prefix`（默认 name 大写、`-` 改为 `_`）。
- `--ref`：仅用于外部 git URL layout；内建 layout 或本地路径传 `--ref` 报错。

### 输出

- 复制 layout 的 tracked 文件（内建 layout 复制其全部模板文件），并改写模块路径、项目名、环境前缀；写 `kratos-kit.toml`。
- 目标目录必须为空（或只含 `.git`）；不自动 `git init`；不自动执行 `make setup` / `make gen`。
- layout 路径记录规则：内建写 `layout = "builtin"` 且不写 `ref` / `commit`；外部本地路径存相对项目根、正斜杠；git URL 存 URL + `ref` + 解析后的 `commit`。

### 排除

- `.git`、`_output`、`.tmp`
- `app/**`、`api/**`（保留 `README.md` 目录说明，其余排除；无文件时生成空目录）
- `deploy/compose/services/**`（生成空目录）
- `tools/kratos-kit/templates/**`
- `kratos-kit.toml`（layout 自带的元数据不复制）
- `*.pb.go`、`clients/packages/types/src/gen/**`、`docs/openapi/openapi.yaml`

### 依赖基线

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
- 组件先留空；用户之后用 `app component add --adopt` 登记已有安装。
- 不修改代码、不跑 buf / wire。
- 元数据已存在时报错。
- `--reconcile`：仅用于元数据已存在的项目，补扫 `app/<layer>/*` 并追加缺失的 app 条目；保留 project 条目和已有 app/组件条目，不更新端口/image，不猜组件，不删除条目；与 `--layout` / `--ref` 互斥；没有缺失条目时不写文件；app 同名但层不同时报错。
