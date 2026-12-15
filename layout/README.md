# layout

Go + Kratos v3 的 monorepo 工程脚手架。

## 结构

```
.
├── AGENTS.md / CLAUDE.md        # agent 入口与路由
├── GLOSSARY.md                  # 结构术语
├── Makefile / Makefile.svc      # 构建入口 / 单元共享规则
├── api/<svc>/v1/                # proto 契约与生成 Go
├── app/service/<svc>/           # 领域服务：gRPC-only
├── app/interface/<svc>/         # 接入层：HTTP-only
├── clients/packages/types/      # TS 类型与生成器依赖
├── deploy/compose/              # 本地依赖与服务定义
├── docs/agents/rules/           # 约束正文
├── docs/spec/                   # 项目级规格（使用方补充）
├── pkg/                         # 与业务无关的机制
└── script/                      # Makefile 规则与检查脚本
```

参考实现：

- `app/interface/staff`：接入层原型，HTTP → 下游 gRPC。
- `app/service/fulfillment`：领域服务原型，gRPC → PG/sqlc。

## 快速开始

```bash
make setup
make gen
make build
make test
make lint
```

`make setup` 会从 `.env.dev.example` 生成本地 `.env.dev`（已存在不覆盖）；`make test-it` / `migrate` / `run` 按 app 名派生 `<APP>_DATABASE_DSN`，不需要手工 export。

## 状态

- Makefile 管理、buf 模板、mise 工具链为已定抽象，直接沿用。
- CI 尚未定稿，本仓库暂不含 `.github/workflows/` 与文档检查脚本。
- 业务约束与项目规格由使用方在 `docs/agents/rules/` 与 `docs/spec/` 中补充。
