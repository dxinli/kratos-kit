# AGENTS.md

本文件是 `layout` 脚手架的唯一入口：只放**全局规则、协作约定与路由**。约束正文只在 `docs/agents/rules/`，本文件不复制。

## 项目

`layout`：Go + Kratos v3 的 monorepo 工程脚手架。两类应用：

- `app/service/<svc>`：领域服务，只开 gRPC，持有业务规则与数据权威。
- `app/interface/<svc>`：接入层 / BFF，只暴露 HTTP，调用下游 gRPC，不直连数据库。

应用骨架由 `kratos-kit app new <name> --service|--interface` 生成（模板随 kratos-kit 发布）；新增应用按类型生成骨架，不按个人习惯另造布局。

- 单个 `go.mod`；PostgreSQL 为数据权威，Redis 只放可丢数据，RocketMQ 承载领域事件。
- Makefile 编排全部工具；buf 管契约与生成；mise + `go.mod` 管工具版本。
- CI 由 `.github/workflows/ci.yml` 调用 `make ci` 与 `make test-integration`。

## 常用命令

```bash
make setup                         # 工具链
make gen && git diff --exit-code   # 生成物 + 漂移检测
make test                          # 单元测试
make test-integration              # 真 PG 集成
make lint                          # lint 套件
make buf-breaking                  # 契约破坏检测
make migrate-<svc>                 # 单服务迁移
```

## 路由

**约束（按任务读一份）**

- 技术架构、目录与代码组织、分层职责与技术栈：@docs/agents/rules/arch.md
- API 契约、生成、错误、鉴权、幂等、分页、版本：@docs/agents/rules/api.md
- 配置结构与启动配置生成：@docs/agents/rules/configuration.md
- 测试分层与命令：@docs/agents/rules/test.md
- Makefile 结构、两上下文与 include 纪律：@docs/agents/rules/makefile.md
- 工具链安装与版本唯一事实源：@docs/agents/rules/tools.md

**术语**：根目录 `GLOSSARY.md`。
**项目规格**：`docs/spec/`，本脚手架不内置业务规格，由使用方补充。

## 全局规则

1. 技术决策以 Kratos 官方文档与官方 `kratos-layout` 为准；官方与仓库约束冲突时不得自行裁决，先修约束或骨架模板。
2. 代码、文档、脚本都必须唯一事实源；同一条规则只在一处维护，禁止复制。
3. 约束变更顺序：先改 `docs/agents/rules/`，再动代码；只改代码不改文档的 PR 视为不完整。
4. 各领域不可破项（金额、状态机、数据范围、权限点、生成物、契约、审计、密钥、日志）由使用方在对应规则文件中定义，本脚手架不预设业务约束。

## 本文件的维护

- 只增「全局规则」「协作约定」与「路由」；领域约束进 `docs/agents/rules/`。
- 目标 ≤ 12KB；超过说明正文漏进来了。
- 子文件之间不互相复制条目。
