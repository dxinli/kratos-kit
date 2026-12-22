# `gen proto` 与 `gen api` 实现规格

## 注解

- 形式：proto RPC 注释

  ```proto
  // repo: StoreRepo.FindByID
  rpc GetStore(GetStoreRequest) returns (GetStoreResponse);
  ```

- 与现有 `// perm:` 注释风格一致。
- 生成器读取注解；接口或方法不存在时直接报错。
- 无注解端点按复杂业务处理，只生成 TODO 骨架。

## 生成边界

- `gen proto` 和 `gen api` 都只读 `internal/biz/repo.go`，只写 API 契约或 API 链路文件；不修改 `internal/data/`、`conf.proto`、`config.yaml`、组件目录或 `docs/`（不重新渲染文档）。
- 已有 proto 与已有方法体不被覆盖；批量执行的输出按 Repo、service 与 method 名称排序。
- `gen api` 的生成链路止于 Repo 接口；数据实现由 `gen data` 负责。

## `gen proto`

- 输入：`<app>`；`--all` 或 `--repo <Name>...`；只适用于 service / admin 应用。
- `--all`：为 `biz/repo.go` 中没有对应 proto service 的 Repo 生成标准 CRUD proto。
- `--repo`：只处理指定 Repo 接口名（如 `StoreRepo`）；名字不存在报错；该 Repo 没有实体结构体时报错。
- 存在性按 proto service 判定，不看文件名：扫描 `api/<app>/v1/*.proto`，已有对应 service（实体 `Store` → `StoreService`）即视为已存在。
- 生成策略 create-only：已有 proto 永不改写；目标文件已存在但没有声明对应 service 时报错，不覆盖。
- 输出：`api/<app>/v1/<entity>.proto`；实体 message、五条 CRUD rpc（`Create / Get / List / Update / Delete`），每条带 `// repo:` 注解。
- 不跑 buf / wire / build：只写源码。`*.pb.go` 由 `gen api` 的 buf 步骤生成。
- `--check` 验证 repo.go 的每个 Repo 都有对应 proto service，不检查 `*.pb.go` 新鲜度；interface app 的 `--check` 视为通过，普通执行报错并说明 proto 手写。
- interface app 的本地 proto 手写，不生成 CRUD proto。

## `gen api`

- 输入：`<app>`；`--all` 或 `--proto <path>...`。
- proto 契约是输入：`--all` 处理 `api/<app>/v1/*.proto` 的全部 service；`--proto` 只处理指定文件。
- service / admin 应用上没有 proto 文件时报错，并提示先运行 `gen proto <app> --all`。
- 对每个 RPC：
  - **有注解** `// repo: StoreRepo.FindByID`：
    - 校验 `biz/repo.go` 中存在该接口与方法；不存在直接报错。
    - 生成 `service/<service>.go` 的转换与调用。
    - 生成 `biz/<service>.go` 的 usecase 方法，方法体调用对应 Repo 方法。
    - 链路到 Repo 接口为止；`internal/data/<table>.go` 的实现归 data 模块。
  - **无注解**：按复杂业务处理，生成可编译的 TODO 骨架，不生成 Repo 调用。
- 批量更新 `biz/biz.go`、`service/service.go`、`server` 注册；按 service/method 排序。`server` 构造器的 service 参数插在 `// kratos-kit:server-params` 之前（组件安装的中间件参数留在标记之后），无标记的 v1 骨架保持原行为。
- 只补缺失方法，不覆盖已有方法体。
- 运行 `buf` / `wire` / `tidy` / `build`，并更新编译产物；失败回滚。
- api 不写 `data/`，也不写 conf/config；只读 `biz/repo.go` 的接口。
