# AGENTS.md

本文件是本项目的唯一入口：只放**全局规则、协作约定与路由**。设计/现状在 `docs/spec/`，约束正文在
`docs/agents/rules/`，本文件不复制。

## 项目

本项目是 Go + Kratos v3 的 monorepo 工程。Kratos 把应用分为五种 layer（`interface`、`service`、`admin`、
`job`、`task`），应用按 `app/<layer>/<name>` 组织；项目当前使用其中两种：

- `app/service/<svc>`：领域服务，只开 gRPC，持有业务规则与数据权威。
- `app/interface/<svc>`：接入层 / BFF，只暴露 HTTP，调用下游 gRPC，不直连数据库。

其余 layer 需要时按 Kratos 官方文档调研后引入，不自行发明。应用骨架由
`kratos-kit app new <name> --service|--interface` 生成（模板随 kratos-kit 发布），组件由
`kratos-kit app component add` 安装；新增应用按类型生成骨架，不按个人习惯另造布局。

- 单个 `go.mod`；PostgreSQL 为数据权威，Redis 只放可丢数据，RocketMQ 承载领域事件。
- Makefile 编排全部工具；buf 管契约与生成；mise + `go.mod` 管工具版本。
- CI 由 `.github/workflows/ci.yml` 调用 `make ci` 与 `make test-integration`。

## 文档分层与路由

**约束（按任务读）**

- 架构、目录与代码组织、API 契约、配置、测试约束：@docs/agents/rules/coding.md
- Makefile、工具链、CI 门禁、环境文件、协作与文档约束：@docs/agents/rules/engineering.md

**设计与现状**

- 架构设计基线、目录、请求链路、契约生成、配置、数据、部署：@docs/spec/architecture.md
- 研发协作、环境与工具链、环境文件、生成物与元数据、文档维护：@docs/spec/project-management.md
- 规格分层与项目补充约定：@docs/spec/README.md

**术语与决策**：根目录 `GLOSSARY.md`；决策记录 `docs/adr/`；项目规格在 `docs/spec/` 补充，
项目特有约束追加到 `docs/agents/rules/`。

## 常用命令

```bash
make setup                         # 工具链
make gen && git diff --exit-code   # 生成物 + 漂移检测
make test                          # 单元测试
make test-integration              # 真 PG 集成
make lint                          # lint 套件
make buf-breaking                  # 契约破坏检测
make migrate                       # 全部领域服务的迁移
```

## 全局规则

1. 技术决策以 Kratos 官方文档与官方 `kratos-layout` 为准；官方与仓库约束冲突时不得自行裁决，先修约束或骨架模板。
2. 代码、文档、脚本都必须唯一事实源；同一条规则只在一处维护，禁止复制。
3. 文档变更顺序：设计/流程事实先改 `docs/spec/`，约束先改 `docs/agents/rules/`，再动代码；只改代码不改文档的 PR
   视为不完整。
4. 各领域不可破项（金额、状态机、数据范围、权限点、生成物、契约、审计、密钥、日志）由项目在对应规则文件中定义。

## agent 阅读与写入顺序

- **规划 / 理解改动**：先读 `docs/spec/` 的设计，确定改动位置、影响范围与需同步的文档。
- **实现**：对照 `docs/agents/rules/`；规则是规范性要求的唯一正文。
- **冲突 / 历史**：查 `docs/adr/`；代码、Makefile、配置等是最终事实源，文档与事实源不一致时回修文档。
- **增量 rule**：单条可判定断言 + 作用范围 + 真实存在的检查方式（若有）；保留已有编号（`API-*` 不重排），
  新条目按领域前缀编号；理由放设计文档或 ADR。
- **设计文档**：开头写“何时读 / 何时改”，陈述句写当前事实与设计，每节链接唯一事实源；
  不复制规则正文、工具版本号与完整命令清单。

## 本文件的维护

- 只增「全局规则」「协作约定」与「路由」；领域约束进 `docs/agents/rules/`，设计/现状进 `docs/spec/`。
- 目标 ≤ 12KB；超过说明正文漏进来了。
- 子文件之间不互相复制条目。
