---
paths:
  - "internal/command/project/**"
  - "internal/layout/**"
  - "internal/rewrite/**"
  - "layout/**"
---

# project 域规则

实现规格：`docs/spec/project.md`；元数据见 `docs/spec/metadata.md`；术语查 `GLOSSARY.md`（项目骨架、layout、内建 layout、元数据）。

- 内建 layout 位于仓库根 `layout/`，保留独立 `go.mod`；快照在 `internal/layout/builtin.tar.gz`，变更 `layout/` 后必须运行 `go generate ./internal/layout`，一致性测试会检查快照过期。
- layout 不得携带应用模板、组件目录或组件工具。
- `project new` 排除清单与空目录规则不得随意增减（见 spec）；始终写自己的 `kratos-kit.toml`；目标目录非空（除 `.git`）即失败；不自动 `git init`、`make setup`、`make gen`。
- `--ref` 只用于外部 git URL layout。
- `project init` 只扫描登记，不修改代码、不跑 buf / wire；元数据已存在时拒绝；`--reconcile` 只追加缺失 app 条目，保留已有条目，与 `--layout` / `--ref` 互斥。
- 验证：`go test ./...`、`go test -race ./...`。
