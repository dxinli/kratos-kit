# 契约生成与链路生成分离

`gen api <app> --all` 原先承担两件事：先为 `biz/repo.go` 中没有 proto 的 Repo 生成标准 CRUD proto，再处理全部 proto 生成 service → usecase → Repo 链路。一个命令同时是契约的 producer 和 consumer，`--all` 也因此承担两种含义（处理全部 proto / 补齐缺失 proto）；service app 与 interface app 的 `--all` 行为还不一致。契约生成拆成独立的 `gen proto`，`gen api` 只保留链路生成。

## 决策

生成流水线按产物拆成三个命令，每个命令一个输入、一个输出：

- `gen data`：schema（migrations / sqlc models）→ `biz/repo.go`、data 实现与 queries。
- `gen proto`：`biz/repo.go` 的实体结构体与 Repo 接口 → 标准 CRUD proto。
- `gen api`：proto 契约（以及 `biz/repo.go` 用于校验注解）→ service / usecase / server 注册与 wire。

`gen proto <app>` 的契约：

- 输入 `<app>`，选择参数 `--all` 或 `--repo <RepoName>...`；只适用于 service / admin 应用。interface app 的 proto 手写：普通执行报错，`--check` 视为通过。
- 存在性按 proto service 判定，不看文件名：扫描 `api/<app>/v1/*.proto`，已有 `StoreService` 就认为 `StoreRepo` 已有契约。
- create-only：已有 proto 永不覆盖；目标文件已存在但未声明对应 service 时报错，不覆盖。
- 不跑 buf / wire / build：只写 proto 源码。`*.pb.go` 由随后的 `gen api` 的 buf 步骤生成；`--check` 只验证每个 Repo 都有对应 proto service，不检查 `*.pb.go` 新鲜度。

`gen api <app>` 只处理已有 proto：`--all` = 全部 proto，`--proto` = 指定文件；service / admin 应用一个 proto 都没有时报错并提示先跑 `gen proto`。`--all` 不再隐式补 proto。

## 为什么不并入 gen data

- **文件归属**：`api/<app>/v1/*.proto` 属 API 契约。并入 `gen data` 会打破「data 不写 api 文件」，并让 data 命令携带 API 工具链。
- **手写 Repo**：`biz/repo.go` 是追加式的，手写 Repo 可能没有对应表。`gen data` 是表/迁移驱动且要求已安装 sqlc；并入后这些 Repo 拿不到 CRUD proto，除非 proto 段脱离 `--table` 独立扫描 repo.go，反而让 `--table` 语义更糊。
- **数据后端中立**：`gen data` 按组件声明分派（v1 是 sqlc，后续 ent）。契约生成只依赖 repo.go，与数据后端无关；放进 gen data 会让每个后端重复实现契约输出。
- **单一职责**：`gen proto` 只依赖 `biz/repo.go`，不要求表、sqlc 或迁移存在；命令的 `--all` 也只有一种含义。

## 为什么 gen proto 不跑 buf

契约源码生成与契约编译是两个步骤。`gen proto` 只写 source proto；新 proto 没有被 Go 代码引用，跳过 buf 不会破坏 `go build`。正常流程的下一步 `gen api` 在 build 之前跑 buf，`*.pb.go` 在那里生成。代价是生成的 proto 若有语法/import 问题，要到 `gen api` 的 buf 阶段才暴露；三步流程里只隔一步，可接受。

## 后果

- 常用流程从两条命令变成三条：`gen data --all` → `gen proto --all` → `gen api --all`。每一步可单独 `--dry-run` / `--check`。
- `--all` 在三个命令里分别只有一种含义：全部表 / 全部 Repo / 全部 proto。
- `gen api` 不再创建 proto，回滚范围收缩为链路文件与 buf/wire 产物。
- 文件归属按产物拆开：`api/<app>/v1/*.proto` 归 `gen proto`，`biz/<service>.go`、`service/<service>.go`、`server/*`、`biz/biz.go`、`service/service.go` 归 `gen api`；两者仍同属 API 单元。
- 既有「标准 CRUD proto 由 gen api --all 生成」的表述作废，以 ADR 与 `docs/REQUIREMENTS.md` §3.8/3.9 为准。

## 考虑过的替代方案

- **保留在 gen api，加显式开关**（如 `--sync-proto`）：producer/consumer 仍同居，`--all` 的默认路径仍会顺带建文件，没有真正消除别扭感。
- **并入 gen data**：见上；需要改文件归属硬约束，且漏掉手写 Repo。
- **`gen api` 继续隐式补 proto，同时提供 `gen proto`**：`--all` 仍然双重语义；显式入口与隐式默认并存，维护两套心智模型。