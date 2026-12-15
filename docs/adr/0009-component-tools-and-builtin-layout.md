# 组件工具版本与内建 layout

组件需要工具时，工具安装位置与版本来源此前没有统一：mise 里既有 Go 后端条目（`go:<pkg>`），也有预编译二进制条目；`component.toml` 只声明工具的逻辑名和 `mise`，`go.mod` 的 `tool` 指令又可能被项目直接用来钉 Go 工具版本。结果同一工具可能在 mise 里出现两个后端（裸名 aqua 二进制 + `go:` 条目），组件安装时也会误判缺失再追加一条二进制安装。与此同时，layout 既承担项目骨架又携带了组件工具，导致组件与 layout 对同一工具各写一份。

## 决策

1. **组件配置显式列出工具**：工具声明继续放在 `component.toml`，不另起 JSON/YAML。
2. **Go 工具走 `go-tool`，版本与所属 Go module 统一**：`modules` 条目增加可选 `tools` 列表，列出该 module 内要加入 `go.mod` `tool` 指令的工具包路径（必须位于 module path 内）；工具版本就是该 module 的 `default` / `min`，库与工具不会出现两个版本源。kit 写项目根 `go.mod` 的 `require`（缺失时）与 `tool` 指令（缺失时），不写 `mise.toml`；所有调用通过 `go tool <name>`（如 `gen data` 运行 `go tool sqlc generate`），不依赖 PATH 二进制。
3. **非 Go 工具走 `mise`**：`tools` 条目声明 `name`、`manager = "mise"`、带 backend 的完整 `spec`（如 `aqua:koalaman/shellcheck`）、`default`、`min`；kit 按精确 `spec` key 读写 `mise.toml`，禁止裸名。
4. **多组件合并**：多个组件声明同一 Go module 或同一 mise `spec` 时，取最高 `default` 与最高 `min`，工具列表/约束取并集；已有项目条目仍原样保留、不升级，低于 `min` 报错。
5. **`--dry-run` / `--check` 覆盖工具**：dry-run 列出将新增或保留的 `go.mod` `require` / `tool` 与 `mise.toml` 条目；check 校验组件声明的 tools 存在且版本不低于 `min`。
6. **layout 不带组件工具**：layout 只保留所有应用必需的基础工具；组件所需的工具由组件安装。`sqlc` 组件固定声明 `sqlc` 与 `goose` 两个 Go 工具（版本合并进各自 module 条目），不提供关闭 goose 的开关。
7. **内建 layout**：把 xianke layout 挪入 kratos-kit 仓库根 `layout/`，保留自己的 `go.mod` 作为独立嵌套 module；`project new` / `project init` 未指定 `--layout` 时使用内建 layout，元数据记 `layout = "builtin"`，不写 `ref` / `commit`；显式 `--layout`（本地路径或 git URL）覆盖内建，`--ref` 只用于外部 git URL layout。
8. **内建 layout 的嵌入方式**：`layout/` 是独立 Go module，主 module 不能直接 `go:embed` 其文件，因此把 `layout/` 的确定性快照打包为 `internal/layout/builtin.tar.gz` 并用 `go:embed` 编进二进制；`layout/` 变更后运行 `go generate ./internal/layout` 更新，测试校验快照与 `layout/` 一致。
9. **迁移策略**：当前仍在规范制定阶段，不处理旧项目遗留的 mise `go:` 条目；新规则只按上面的规范写入与检查。

## Considered Options

- **Go 工具继续用 mise go 后端**：与“版本跟 Go 库对应”的目标冲突，版本仍在 `mise.toml` 与 `go.mod` 两处；也保留两个后端碰撞的风险。
- **所有工具统一走 mise**：简单，但 Go 工具与库版本无法通过 MVS 对齐，且需要统一为非 Go 工具的后端规则。
- **把 Go 工具版本单独写在 `tools` 的 `module`/`default`/`min`**：库和工具同 module 时仍有两个版本字段，容易漂移；并入 module 条目只有一处版本。
- **组件只校验工具、不安装**：避免替用户选后端，但违背“缺失时写默认版本”的现有策略，新生成项目无法直接生成。
- **内建 layout 留在仓库外并用相对路径引用**：实现最简单，但安装后的 CLI 找不到源码树；嵌入快照不依赖工作目录。
- **直接 `go:embed` `layout/`**：Go 拒绝嵌入不同 module 的文件；去掉 `layout/go.mod` 又会破坏 layout 自身模块与项目模板的 `go.mod`。

## Consequences

- `component.Module` 增加 `Tools []string`；`component.Tool` 改为 `Name` / `Manager`（仅 `mise`）/ `Spec` / `Default` / `Min`。
- sqlc 安装写入 `go.mod` 的 `github.com/sqlc-dev/sqlc`、`github.com/pressly/goose/v3` require 与对应 `tool` 指令，不再创建 `mise.toml`；layout 的 `mise.toml` 移除 sqlc / goose，Makefile 改为 `go tool sqlc` / `go tool goose`。
- 已有项目若仍带 legacy mise `go:` 条目，不在本轮清理；规范稳定后再决定迁移或冲突检测。
- `layout/` 进入主仓库后，`gofmt -l .` 会覆盖其 Go 文件；它是独立 module，不参与主 module 的 `go test ./...`。
- 内建 layout 快照是一个需要维护的生成物；测试在快照过期时失败并提示生成命令。

**Status**: accepted (2026-12-15)。关联 ADR-0002、ADR-0003。
