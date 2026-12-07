# CLAUDE.md

本文件是 `kit/code-gen` 的 agent 入口：只放硬约束与路由。需求正文在 `REQUIREMENTS.md`，术语在 `../GLOSSARY.md`，本文件不复制。

## 开始工作前

1. 读 `REQUIREMENTS.md`（命令、输入输出、测试、验收）。
2. 读 `../GLOSSARY.md`（数据单元、应用骨架、Compose 片段、组装、注解等）。
3. 本文件只读硬约束；与需求冲突时先改需求，再改代码。

## 硬约束

- 模块 `github.com/dxinli/kratos-kit`；CLI 用 `cobra` + `pflag`。
- 命令：`new`、`app`、`gen data`、`gen api`；`gen` 的旧层开关（`--service/--server/--biz/--data`）不使用。
- `new --layout` 必填，v1 无默认模板地址；`app` 的 `--image-prefix` 默认 module 最后一段。
- `--table` / `--downstream` / `--proto` 用 `StringSlice`；`--all` 与显式列表互斥；`--dry-run` / `--check` 互斥。
- 文件级归属，不是目录级：
  - data 拥有 `biz/repo.go`、`data/<table>.go`、`data/<downstream>.go`、`data/queries/*.sql`、`data/data.go`、`internal/conf/conf.proto`、`configs/config.yaml`（数据相关字段）。
  - api 拥有 `api/<app>/v1/*.proto`、`biz/<service>.go`、`service/<service>.go`、`server/*`、`biz/biz.go`、`service/service.go`。
  - `app` 拥有应用骨架与 `deploy/compose/services/<name>.yml`；`new` 不复制这些；data/api 批量不改应用骨架与 Compose 片段。
  - **api 不写 `data/`，也不写 conf/config**；只读 `biz/repo.go` 的结构体与接口。
  - data 不写 api 文件；写数据相关 conf/config，保留 server 配置。
- `new` 排除 `app/**`、`api/**`、`deploy/compose/services/**`、`*.pb.go`、`clients/packages/types/src/gen/**`、`docs/openapi/openapi.yaml`；生成空目录。
- `app` 生成应用骨架、conf/config 与 `deploy/compose/services/<name>.yml`；占位 `Ping`。
- data 的 schema：sqlc 读 migrations（dummy query + `models.go`）；表名扫 `CREATE TABLE`；不接 PG、不用 `pg_query_go`。
- 主键约定：`id` 或 `<单数表名>_id`；整数 identity / uuid 用 DB 默认，text 由调用方给；时间统一 `*time.Time`；enum 先按 string。
- `biz/repo.go` 追加式生成：只追加缺失的结构体、接口、方法；不覆盖已有声明；手写类型可直接写在 `repo.go`，不建 `repo_custom.go`。
- 注解 `// repo: Interface.Method`：有注解生成 service → usecase → Repo 调用链；无注解出 TODO 骨架；注解目标不存在直接报错。
- `gen api --all` 先为 `biz/repo.go` 中没有对应 proto 的 Repo 生成标准 CRUD proto，再处理全部 proto；`--proto` 只处理指定文件，不生成新 proto。
- 批量 `gen data --all`、`gen api --all`：按表/service 排序；只补缺失；不覆盖已有实现。
- 复杂业务只出可编译骨架，不生成业务逻辑。
- 不写 ADR；需求变更改 `REQUIREMENTS.md`，术语变更改 `../GLOSSARY.md`，约束变更改本文件。

## 生成器职责

- data：读 migrations（service）或下游 proto（interface），生成叶子文件、`biz/repo.go`、`data/data.go`、数据相关 conf/config。
- api：读 proto 与 `biz/repo.go`，生成 usecase/service/server；不读 `data/`，不写 conf/config。
- app：生成应用骨架、conf/config、`deploy/compose/services/<name>.yml`；不跑 `make gen`。

## 检查

- 重复执行不产生重复声明或 ProviderSet 条目。
- service 应用：data 单独可编译；api 依赖 `biz/repo.go`。
- interface 应用：data 同时写 `Clients` 字段与 endpoint，`data/data.go` 单独可编译。
- `app` 生成的 Compose 片段包含正确的端口与 healthcheck。
