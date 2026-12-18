---
paths:
  - "internal/command/gen/proto/**"
  - "internal/command/gen/api/**"
  - "internal/crudproto/**"
  - "internal/proto/**"
  - "internal/repo/**"
---

# gen proto / gen api 域规则

实现规格：`docs/spec/gen-proto-api.md`；文件归属见 `docs/spec/conventions.md`；术语查 `GLOSSARY.md`（API 契约、API 组装、API 单元、注解、生成链路、标准 CRUD proto、Usecase）。

- `gen proto` 只适用于 service / admin 应用，只读 `biz/repo.go`，只写 `api/<app>/v1/*.proto`；存在性按 proto service 判定；create-only，已有 proto 永不改写；不跑 buf / wire / build，`*.pb.go` 由 `gen api` 生成；interface 的 `--check` 视为通过，普通执行报错。
- 注解 `// repo: Interface.Method`：目标接口或方法不存在直接报错；有注解生成 service → usecase → Repo 调用链，无注解出可编译 TODO 骨架。
- `gen proto` 与 `gen api` 都不写 `data/`、conf/config；`gen api` 不写 proto；service / admin 无 proto 时报错并提示先运行 `gen proto <app> --all`。
- 只补缺失方法，不覆盖已有方法体；批量输出按 service / method 排序；更新 `biz/biz.go`、`service/service.go`、server 注册。
- `gen api` 的 service 构造器参数插在 `// kratos-kit:server-params` 之前，组件中间件参数留在标记之后；无标记的 v1 骨架保持原行为。
- `gen api` 运行 buf / wire / tidy / build 并更新编译产物，失败回滚；用项目级 buf 配置加 `--path`，不引入 app 专用 buf 模板。
- 验证：`go test ./...`；`gen proto` 不产生 `*.pb.go`；`gen api` 生成后项目可编译。
