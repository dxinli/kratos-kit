---
paths:
  - "internal/command/project/**"
  - "internal/layout/**"
  - "internal/rewrite/**"
  - "layout/**"
---

# project 域规则

实现规格：`docs/spec/project.md`；preset/blueprint 见 `docs/spec/preset.md`、`docs/spec/blueprint.md`；元数据见 `docs/spec/metadata.md`；迁移见 `docs/migration.md`；术语查 `GLOSSARY.md`（项目骨架、layout、内建 layout、preset、blueprint、元数据）。

- 内建 layout 位于仓库根 `layout/`，保留独立 `go.mod`；快照在 `internal/layout/builtin.tar.gz`，变更 `layout/` 后必须运行 `go generate ./internal/layout`，一致性测试会检查快照过期。
- layout 只保留项目骨架与核心文档/核心规则；不得携带应用模板、组件目录、组件工具、preset 或能力规则包源。
- `project new` 排除清单与空目录规则不得随意增减（见 spec）；始终写自己的 `kratos-kit.toml`；普通新建目标目录非空（除 `.git`）即失败，仅 preset/blueprint 模式允许预置 `blueprint.toml` 与 `docs/adr/*.md`；不自动 `git init`、`make setup`、`make gen`。
- `project new --preset --blueprint` 复用的固定步骤为 skeleton → app new → component add → 初始文档渲染，每步原子、成功后写元数据、失败保留已完成前缀并支持 `--resume`；`--dry-run` 不写盘（含元数据与目标目录）；没有 preset/blueprint 时保持旧骨架流程与摘要输出。
- `--ref` 只用于外部 git URL layout / preset；`--preset-ref` 只用于 git URL preset。
- `project init` 只扫描登记，不修改代码、不跑 buf / wire、不写文档；不探测/不写 preset；元数据已存在时拒绝；`--reconcile` 只追加缺失 app 条目，保留已有条目（含 preset 字段），与 `--layout` / `--ref` 互斥。
- 验证：`go test ./...`、`go test -race ./...`、根命令接缝与 golden 测试。
