# 测试约束

## 分层

- 单元：`biz` 纯逻辑（状态迁移、规则求值、分配、守卫、权限判定），表驱动；`make test`；进 PR 门禁。
- 集成：`data` 与跨服务事务，连真 PG；每包独立测试库，先跑 goose 迁移；`make test-integration`；进 PR 门禁。
- 端到端：按项目需要补充 staging 冒烟；不进 PR 门禁。

## CI

`.github/workflows/ci.yml` 只调用 Makefile 目标：`gates` job 跑 `make ci`（build → vet → lint → shellcheck → test → 生成物漂移 → buf-breaking → compose-config）；`integration` job 用 `ENV=ci` 与 `.env.ci` 复用同一份 compose，跑 `make test-integration`。命令只保留 Makefile 一处事实源，YAML 只连 job/step/缓存。
