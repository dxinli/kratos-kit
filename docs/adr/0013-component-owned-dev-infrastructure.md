# 组件拥有本地开发基础设施，layout 只保留通用入口

## 背景

layout 的 `deploy/compose/docker-compose.dev.yml` 曾固定写死 PostgreSQL、Redis 与 RocketMQ 5.x 服务定义，`.env.example` / `.env.ci` 固定写 PostgreSQL 变量，`script/deploy.sh` 固定实现 PostgreSQL DSN 派生、数据库创建与 goose 迁移。这样即使 `minimal` 项目没有任何组件，也会携带整套默认栈；新增数据库/MQ 组件只能改 layout 或覆盖文件，preset 无法独立选择技术栈。

## 决策

按“单一方向 preset → 组件”收敛：preset/blueprint 只决定应用与组件选择；组件目录拥有组件自身的本地开发贡献，kit 安装组件时把这些贡献渲染到项目根。

1. 组件清单增加可选 `[dev]`：`compose` / `env` / `script` 为组件目录内模板，安装时分别渲染到 `deploy/compose/dev/<component>.yml`、`.env`、`.sh`。v1 中 `postgres` 提供服务片段、默认 env 与 DSN/数据库准备脚本；`redis`、`rocketmq` 提供服务片段；`sqlc` 提供 goose 迁移脚本。
2. layout 只保留通用骨架：`deploy/compose/docker-compose.dev.yml` 仅声明项目名与空 `services`；`Makefile` / `deploy.mk` 合并 `deploy/compose/dev/*.yml` 与 `*.env`；`script/deploy.sh` 通用加载组件 env 与脚本钩子（DSN、本地依赖准备、迁移），不内置具体组件知识；`.env.example` / `.env.ci` 只保留通用骨架与优先级说明。
3. 单一事实源方向：preset 选择组件 → 组件清单声明 dev 贡献 → 安装结果写入 `deploy/compose/dev/`；preset 不另外声明 compose 服务、环境变量或 DSN 规则。环境变量优先级固定为 shell/命令行 > 项目 `.env.<env>` > 组件默认 env。
4. 安装语义沿用组件安装四态：缺失时创建、已有文件不覆盖、未登记但目标文件已存在时报错需 `--adopt`、`--dry-run`/`--check` 覆盖 dev 文件、失败回滚包含 `deploy/compose/dev/`。
5. CI workflow 的 `gates` 与 `integration` job 保留在 layout：YAML 只调用 Make 目标（CI-01）；integration 所需依赖由已安装组件的 dev 片段与钩子提供，无数据组件/迁移应用时不启动本地依赖。

## 取舍

- **继续在 layout 固定默认栈**：简单，但 minimal 项目携带未使用服务，且新增/替换技术栈必须改 layout；被否决。
- **在 preset 中重复声明 compose/env/DSN**：preset 与组件目录形成两份事实源，组件升级或新增需同步修改 preset；被否决。
- **由组件直接改写 layout 的 `docker-compose.dev.yml`**：多组件并发/回滚与消费者编辑冲突，中心文件成为多写者；改为按组件写独立片段、Make 只读合并。
- **把 integration job 从 layout 移除**：会让 CI 对不同项目结构不一致，且 YAML 本身不携带组件事实；保留通用 job，把技术栈事实放到组件侧。

## 影响

- `internal/component` 清单解析/校验支持 `[dev]`；`internal/component/install` 计划、写入、检查、回滚覆盖 `deploy/compose/dev/`。
- layout 的 compose、env 模板与 `deploy.sh` 去除默认栈硬编码；测试与 golden 更新。
- 修订 ADR-0010 第 8 项“组件不修改 layout dev compose，内建 layout 提供 RocketMQ”的边界：改为组件提供独立 dev 片段，layout 仅通用入口。

**Status**: accepted (2026-12-23)。修订 ADR-0010 第 8 项与 ADR-0011 中 layout 携带 dev compose 的细节；关联 ADR-0010、ADR-0011。
