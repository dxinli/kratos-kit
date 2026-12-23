# 介绍

Go + Kratos v3 的 monorepo 工程。

## 快速开始

前置工具 Go、mise（以及组件 setup 钩子所需的 Node、pnpm 等）需由用户安装并在 `PATH` 中；`make setup` 按各版本事实源安装 Go modules、mise 工具与组件依赖，并从 `.env.example` 生成本地 `.env.dev`（已存在不覆盖）。

```bash
make setup
make gen
make build
make test
make lint
```

`run` / `migrate` / `test-integration` 会加载并导出 `.env.<env>` 的变量（shell/命令行环境变量优先），不需要手工 export。

应用与契约由 kratos-kit 生成，使用流程见 [`docs/spec/project-management.md`](docs/spec/project-management.md) §2.3。

## 文档

- agent 入口与路由：[`AGENTS.md`](AGENTS.md)
- 设计与现状：[`docs/spec/architecture.md`](docs/spec/architecture.md)、
  [`docs/spec/project-management.md`](docs/spec/project-management.md)
- 约束正文：[`docs/agents/rules/coding.md`](docs/agents/rules/coding.md)、
  [`docs/agents/rules/engineering.md`](docs/agents/rules/engineering.md)、
  [`docs/agents/rules/adr.md`](docs/agents/rules/adr.md)
- 术语与决策：[`GLOSSARY.md`](GLOSSARY.md)、[`docs/adr/`](docs/adr/)
- 规格分层与项目补充约定：[`docs/spec/README.md`](docs/spec/README.md)
