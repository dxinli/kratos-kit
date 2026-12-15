# 工具链安装规范

## 1. 版本唯一事实源

| 事实源 | 管辖 | 安装者 |
|---|---|---|
| go.mod 的 `toolchain` 行 | Go 版本 | Go 自身（按 go.mod 自动选） |
| go.mod 的 `tool` 指令 | Go 生成工具 | `go tool` |
| mise.toml | 生成器与 linter | mise |
| clients/packages/types/package.json + pnpm-lock.yaml | Node 与 pnpm 版本（engines.node / packageManager）、JS 依赖（含 TS 生成器） | pnpm（本地本机，CI 独立步骤） |

版本号只许出现在上表四个文件；YAML、文档、README 禁止另写。具体哪些工具看各文件内容。

## 2. 安装工具链

`make setup` 命令从零装到可构建、可生成，幂等；实现是 `script/install-tools.sh`，根 `Makefile` 转发。

## 3. CI 同源

CI 与本地同一事实源（mise-action 读 mise.toml / setup-go 读 go.mod / setup-node 与 pnpm action 读 types/package.json），禁止在 workflow YAML 另写版本号。CI 尚未定稿，本脚手架暂不提供 workflow；确定后在此补充 YAML 纪律。

## 4. 新增与升级

- Go 工具：`go get -tool <pkg>@<version>` → `make gen` → 提交 go.mod/go.sum 与生成物，逐个工具升级。
- mise 工具：只改 mise.toml 一处，本地重跑 `make setup` 生效。
- TS 工具：只改 types/package.json，重跑 `pnpm install` 后 `make gen`。
- 新增工具不改脚本与 Makefile：三者都从各自事实源解析，自动纳入。
