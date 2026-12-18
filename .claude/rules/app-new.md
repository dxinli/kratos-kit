---
paths:
  - "internal/command/app/new/**"
---

# app new 域规则

实现规格：`docs/spec/app.md`；文件归属见 `docs/spec/conventions.md`；术语查 `GLOSSARY.md`（应用骨架、应用层、占位契约、Compose 片段）。

- 应用模板内嵌在 `internal/command/app/new/internal/templates`，按 `app/`、`api/`、`compose/`、`docker/` 输出根组织；`admin` 复用 `service` 模板，仅输出目录与元数据 `layer` 不同；路径与内容都用 `text/template` 渲染。
- 面向 Kratos v3：import `github.com/go-kratos/kratos/v3`，日志用 `log/slog`。
- 骨架不得包含 `Data` 消息、`Data data = 2`、`Clients`、`data:` 配置或任何数据层/组件产物；`config.yaml` 只含 `server`。
- 骨架形态以模板为准：server 构造器带 `// kratos-kit:server-params`，中间件链预留 `middleware-tracing` / `middleware-logging` / `middleware-auth` 槽位，`server.go` 带 `// kratos-kit:server-providers`，`internal/data/data.go` 带 `data-fields` / `data-params` / `providers` 等标记，service / admin `cmd/main.go` 带 `app-params` / `app-servers`；不做 nil 兜底，不做配置字段的 nil/空值校验。
- 占位契约、错误枚举 `error_reason.proto`、`Makefile` 形态按 spec 固定，不引入 app 专用 buf 模板，不更新 buf 配置。
- Dockerfile / Compose 片段按 spec 的构建上下文、运行镜像、非 root、`EXPOSE`、`build:` 约定。
- 模板先渲染到内存并 gofmt，成功后才写盘；失败删除本次创建的文件/目录；不自动执行 `make gen`；不接受组件参数。
- 验证：golden 测试；生成后在生成项目里 `go build ./...`。
