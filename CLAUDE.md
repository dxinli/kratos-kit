# CLAUDE.md

仓库根入口。需求见 `docs/REQUIREMENTS.md`，术语见 `GLOSSARY.md`，布局决策见 `docs/adr/`。

## 开始工作前

1. 读 `docs/REQUIREMENTS.md`（命令、输入输出、测试、验收）。
2. 读 `GLOSSARY.md`（数据单元、应用骨架、Compose 片段、组装、注解等）。
3. 遵守下面的硬约束；与需求冲突时先改需求，再改代码。

## 硬约束

- 模块 `github.com/dxinli/kratos-kit`；CLI 用 `cobra` + `pflag`。
- 布局：根 `main.go` 拥有命令树与 `execute` 接缝；命令实现放 `internal/<domain>`（`project`、`app`、`gen`），命令包导出 `NewCommand()`，`RunE` 通过 `cmd.OutOrStdout()` / `cmd.ErrOrStderr()` 取输出流。共享代码按概念命名（`internal/layout`、`internal/rewrite`、`internal/proto`、`internal/repo`），出现第二个调用方再抽；不建 `internal/cli`、`internal/pkg`。
- 应用模板契约：模板内嵌在 `internal/app/templates`，按 `app/`、`api/`、`compose/` 三个输出根组织；`app/` 用 base + layer 叠加，路径与内容都用 `text/template` 渲染；layout 不携带模板。
- 应用模板面向 Kratos v3：生成代码 import `github.com/go-kratos/kratos/v3`，日志用 `log/slog`；模板与生成项目的 v3 依赖保持一致。
- 命令：`new`、`app new`、`gen data <app>`、`gen api <app>`；应用名全局唯一，`gen` 不接受 `--layer`；`gen` 的旧层开关（`--service/--server/--biz/--data`）不使用。
- `new --layout` 必填，v1 无默认模板地址；`app new` 的 `--image-prefix` 默认 module 最后一段；`EnvPrefix` 由 `<name>` 派生（大写，`-` → `_`）。
- `--table` / `--downstream` / `--proto` 用 `StringSlice`；`--all` 与显式列表互斥；`--dry-run` / `--check` 互斥。
- 文件级归属，不是目录级：
  - data 拥有 `biz/repo.go`、`data/<table>.go`、`data/<downstream>.go`、`data/queries/*.sql`、`sqlc.yaml`、`data/data.go`、`internal/conf/conf.proto`、`configs/config.yaml`（数据相关字段）。
  - api 拥有 `api/<app>/v1/*.proto`、`biz/<service>.go`、`service/<service>.go`、`server/*`、`biz/biz.go`、`service/service.go`。
  - `app new` 拥有应用骨架、`deploy/compose/services/<name>.yml` 与本单元编译产物（`conf.pb.go`、`api/<name>/v1/*.pb.go`、`cmd/wire_gen.go`）；`new` 不复制这些；data/api 批量不改应用骨架与 Compose 片段。
  - **api 不写 `data/`，也不写 conf/config**；只读 `biz/repo.go` 的结构体与接口。
  - data 不写 api 文件；写数据相关 conf/config，保留 server 配置。
- `new` 排除 `app/**`、`api/**`、`deploy/compose/services/**`、`tools/kratos-kit/templates/**`、`*.pb.go`、`clients/packages/types/src/gen/**`、`docs/openapi/openapi.yaml`；生成空目录。
- `app new` 生成应用骨架、conf/config、`deploy/compose/services/<name>.yml` 与本单元编译产物；service 只含 `Server.grpc` + `Data` 且只建空 `migrations/`，interface 只含 `Server.http`；`sqlc.yaml` 与 `queries/` 由 `gen data` 首次建表生成；占位 `Ping`。
- 应用骨架以 layout 参考应用 `app/service/fulfillment`、`app/interface/staff` 为准：`conf.proto` 用扁平 `ServerGRPC`/`ServerHTTP`/`Database` 与 CEL；`Bootstrap.Validate()` 用 protovalidate；server 用 conf getter + 层 timeout 方法 + `recovery`/`validation` 中间件，不做 nil 兜底；占位 proto 为 `service <PascalName>`、`string msg`；service/usecase 文件为 `<name>.go`；`Makefile` 是 `include ../../../Makefile.svc`。
- `app new` 用项目级 `buf.gen.config.yaml` / `buf.gen.yaml` 加 `--path` 生成编译产物，不引入 app 专用 buf 模板；不更新 buf 配置；interface 的 TS/OpenAPI 由 layout 的 `buf.gen.client.yaml` 按 `app/interface/*` 生成。
- data 的 schema：sqlc 读 migrations（dummy query + `models.go`）；表名扫 `CREATE TABLE`；不接 PG、不用 `pg_query_go`。
- 主键约定：`id` 或 `<单数表名>_id`；整数 identity / uuid 用 DB 默认，text 由调用方给；时间统一 `*time.Time`；enum 先按 string。
- `biz/repo.go` 追加式生成：只追加缺失的结构体、接口、方法；不覆盖已有声明；手写类型可直接写在 `repo.go`，不建 `repo_custom.go`。
- 注解 `// repo: Interface.Method`：有注解生成 service → usecase → Repo 调用链；无注解出 TODO 骨架；注解目标不存在直接报错。
- `gen api <app> --all` 先为 `biz/repo.go` 中没有对应 proto 的 Repo 生成标准 CRUD proto，再处理全部 proto；`--proto` 只处理指定文件，不生成新 proto。
- 批量 `gen data <app> --all`、`gen api <app> --all`：按表/service 排序；只补缺失；不覆盖已有实现。
- 复杂业务只出可编译骨架，不生成业务逻辑。
- 布局/架构决策写 `docs/adr/`；需求变更改 `docs/REQUIREMENTS.md`，术语变更改 `GLOSSARY.md`，约束变更改本文件。

## Agent skills

### Issue tracker

Issues and specs live as GitHub issues in `dxinli/kratos-kit`. See `docs/agents/issue-tracker.md`.

### Triage labels

Five canonical triage roles mapped to `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root `GLOSSARY.md` plus `docs/adr/`. See `docs/agents/domain.md`.
