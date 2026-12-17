# layout

Go + Kratos v3 的 monorepo 工程。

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
├── docs/spec/                   # 设计文档（架构、项目管理）与项目规格
├── docs/agents/rules/           # 约束正文（coding、engineering）
├── docs/adr/                    # 决策记录
├── pkg/                         # 与业务无关的机制
└── script/                      # Makefile 规则与检查脚本
```

应用与契约由 kratos-kit 生成：

- `kratos-kit app new <name> --service|--interface`：生成应用骨架与占位契约。
- `kratos-kit app list`、`kratos-kit app component list/add`：查看应用与组件状态、安装数据/下游/中间件组件。
- `kratos-kit gen data|proto|api`：生成数据层、契约与 API 链路。

使用顺序（查看现状 → 新增/安装 → 生成）见
[`docs/spec/project-management.md`](docs/spec/project-management.md) §2.4。

## 文档

- 设计文档（当前事实与实现落点）：[`docs/spec/architecture.md`](docs/spec/architecture.md)、
  [`docs/spec/project-management.md`](docs/spec/project-management.md)。
- 可执行约束：[`docs/agents/rules/coding.md`](docs/agents/rules/coding.md)、
  [`docs/agents/rules/engineering.md`](docs/agents/rules/engineering.md)。
- 分层说明与项目补充约定：[`docs/spec/README.md`](docs/spec/README.md)；agent 入口与路由：[`AGENTS.md`](AGENTS.md)。

## 快速开始

前置工具 Go、mise、Node、pnpm 需由用户安装并在 `PATH` 中；`make setup` 按各版本事实源安装 Go modules、mise 工具与 pnpm 依赖。

```bash
make setup
make gen
make build
make test
make lint
```

`make setup` 会从 `.env.example` 生成本地 `.env.dev`（已存在不覆盖）；`run` / `migrate` / `test-integration` 会加载并导出 `.env.<env>` 的变量（shell/命令行环境变量优先），`<APP>_DATABASE_DSN` 未设置时按 app 名派生，不需要手工 export。

## 状态

- Makefile 管理、buf 模板、mise 工具链为已定抽象，直接沿用。
- CI 由 `.github/workflows/ci.yml` 调用 `make ci` 与 `make test-integration`。
- 设计文档在 `docs/spec/`，约束正文在 `docs/agents/rules/`；项目特有设计/业务规格在
  `docs/spec/` 补充，项目特有约束追加到 `docs/agents/rules/`。
