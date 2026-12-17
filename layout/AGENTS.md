# AGENTS.md

本文只记录**全局规则、协作约定与文件路由**。

## 项目

本项目是 Go + Kratos v3 的 monorepo 工程。

1. 前端 

`clients/<name>`，`package` 是共享库，其他的每个子目录代表一个前端应用

2. 后端

Kratos 把应用分为五种 layer，应用按 `app/<layer>/<name>` 组织；项目当前使用其中三种：

- `service`：领域服务，只开 gRPC 对内服务，持有业务规则与数据权威。
- `admin`：区别于 service，更多是面向运营测的服务，通常数据权限更高，隔离带来更好的代码级别安全。
- `interface`：接入层 BFF，接受来自用户的请求，只暴露 HTTP，负责端视图、聚合、鉴权前置与下游协议转换；

上述三类应用必须使用工具`kratos-kit`创建，不按个人习惯另造布局，其余 layer 需要时按 Kratos 官方文档调研后带着方案让用户决策，不自行发明。

- 全仓库共用根目录一个 go.mod；新增服务不建 go.mod，依赖加到根模块。

## 文档分层与路由

**约束（按任务读）**

- 架构、目录与代码组织、kratos-kit 应用/组件/生成约束、API 契约、配置、测试约束：@docs/agents/rules/coding.md
- Makefile、工具链、CI 门禁、环境文件、协作与文档约束：@docs/agents/rules/engineering.md

**设计与现状**

- 架构设计基线、目录、请求链路、契约生成、配置、数据、部署：@docs/spec/architecture.md
- 研发协作、环境与工具链、环境文件、生成物与元数据、文档维护：@docs/spec/project-management.md
- 规格分层与项目补充约定：@docs/spec/README.md

**项目元数据**：

[`kratos-kit.toml`](./kratos-kit.toml)（由 `kratos-kit project new` 生成；只读，只能 kratos-kit 工具写入）

**术语与决策**：根目录 `GLOSSARY.md`；决策记录 `docs/adr/`；项目规格在 `docs/spec/` 补充，
项目特有约束追加到 `docs/agents/rules/`。

## 常用命令

Makefile（构建、生成与门禁）：

```bash
make setup                         # 工具链
make gen && git diff --exit-code   # 生成物 + 漂移检测
make test                          # 单元测试
make test-integration              # 真 PG 集成
make lint                          # lint 套件
make buf-breaking                  # 契约破坏检测
make migrate                       # 全部领域服务的迁移
```

kratos-kit（应用、组件与骨架生成，详情参照 help 子命令）：

```bash
kratos-kit app list                                  # 已登记应用（--json / --check）
kratos-kit app new <name> --service                  # 或 --interface；端口 --grpc-port / --http-port，--image-prefix
kratos-kit app component list [<app>]                # 组件目录 / 已装组件（--json）
kratos-kit app component add <app> <component>...    # 安装组件（--adopt / --dry-run / --check）
kratos-kit gen data <app> --all                      # service 表数据层；interface 用 --downstream <app>.<RpcService>
kratos-kit gen proto <app> --all                     # service 标准 CRUD proto
kratos-kit gen api <app> --all                       # API 链路（已有 proto）
```

## 全局规则

1. 技术决策以 Kratos 官方文档与官方 `kratos-layout` 为准；官方与仓库约束冲突时不得自行裁决，带着提议让用户决策。
2. 代码、文档、脚本都必须唯一事实源；同一条规则只在一处维护，禁止复制。
3. 文档变更顺序：设计/流程事实先改 `docs/spec/`，约束先改 `docs/agents/rules/`，再动代码；只改代码不改文档的 PR
   视为不完整。

## agent 阅读与写入顺序

- **规划 / 理解改动**：先读 `docs/spec/` 的设计，确定改动位置、影响范围与需同步的文档。
- **实现**：对照 `docs/agents/rules/`；规则是规范性要求的唯一正文。
- **冲突 / 历史**：查 `docs/adr/`；代码、Makefile、配置等是最终事实源，文档与事实源不一致时回修文档。
- **增量 rule**：单条可判定断言 + 作用范围 + 真实存在的检查方式（若有）；保留已有编号（`API-*` 不重排），
  新条目按领域前缀编号；理由放设计文档或 ADR。
- **设计文档**：开头写“何时读 / 何时改”，陈述句写当前事实与设计，每节链接唯一事实源；
  不复制规则正文、工具版本号与完整命令清单。

## 本文件的维护

- 目标 ≤ 12KB；超过说明正文漏进来了。
- 子文件之间不互相复制条目。
