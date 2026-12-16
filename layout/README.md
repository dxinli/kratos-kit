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

应用与契约由 kratos-kit 生成：

- `kratos-kit app new <name> --service|--interface`：生成应用骨架与占位契约。
- `kratos-kit app component add`：安装数据、下游与中间件组件。
- `kratos-kit gen data|proto|api`：生成数据层、契约与 API 链路。

## 快速开始

```bash
make setup
make gen
make build
make test
make lint
```

`make setup` 会从 `.env.example` 生成本地 `.env.dev`（已存在不覆盖）；Make 把 `.env.<env>` 的变量导出给 `run` / `migrate` / `test-integration`（shell/命令行环境变量优先），`<APP>_DATABASE_DSN` 未设置时按 app 名派生，不需要手工 export。

## 状态

- Makefile 管理、buf 模板、mise 工具链为已定抽象，直接沿用。
- CI 由 `.github/workflows/ci.yml` 调用 `make ci` 与 `make test-integration`。
- 业务约束与项目规格由使用方在 `docs/agents/rules/` 与 `docs/spec/` 中补充。
