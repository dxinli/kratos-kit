# 工程与协作约束

本文件是 Makefile、工具链、CI、环境文件与协作约束的唯一正文。设计背景与工具链全貌见
[`docs/spec/project-management.md`](../../spec/project-management.md)。条目编号稳定，供评审与 agent 引用。

## 1 Makefile 构建约束

- **MAKE-01**：同一份规则文件在两个上下文解析（根与单元）；单元上下文没有 `tools.mk`，单元规则的子进程不得假设 mise 工具或 `protoc-gen-es` 在 PATH。
- **MAKE-02**：规则文件不自包含：`common.mk` 必须由编排器 `include`；规则文件头部不得写 `ROOT_DIR` 推导或 `include common`。
- **MAKE-03**：规则文件依赖关系由编排层通过 `include` 顺序固定：`Makefile` 固定 `common → tools → golang → gen → deploy → check`；`Makefile.svc` 固定 `common → golang → deploy`。
- **MAKE-04**：include 路径一律绝对（从 `ROOT_DIR` 出发）；唯一允许相对路径的是 app Makefile 的 `include ../../../Makefile.svc`。
- **MAKE-05**：单元命令只定义在规则文件的模式目标（`.%`）中，`Makefile.svc` 分发时匹配（如 `.orders`），不定义显式目标。
- **MAKE-06**：根侧命令不用相对路径：`go.lint`、`cover`、`tidy` 都从根跑。
- **MAKE-07**：禁止反向引用根：`$(MAKE) -C $(ROOT_DIR) <目标>` 不出现在分发链上。
- **MAKE-08**：加单元命令：写规则文件的模式目标，`Makefile.svc` 加一行分发。

## 2 工具链约束

- **TOOL-01**：版本号只许出现在四个版本事实源（`go.mod` 的 `toolchain` 行与 `tool` 指令、`mise.toml`、`clients/packages/types/package.json` + `pnpm-lock.yaml`）；YAML、文档、README 禁止另写版本号。
- **TOOL-02**：Go 生成工具由 `go.mod` 的 `tool` 指令管理，一律通过 `go tool <name>` 调用。
- **TOOL-03**：生成器与 linter（buf、openapi 生成器、golangci-lint、shellcheck 等）由 `mise.toml` 管理；只改 `mise.toml` 一处，本地重跑 `make setup` 生效。
- **TOOL-04**：Node 与 pnpm 版本（`engines.node` / `packageManager`）及 JS 依赖（含 TS 生成器）由 `clients/packages/types/package.json` + `pnpm-lock.yaml` 管理；只改 `package.json`，重跑 `pnpm install` 后 `make gen`。
- **TOOL-05**：Go 工具升级：`go get -tool <pkg>@<version>` → `make gen` → 提交 `go.mod`/`go.sum` 与生成物，逐个工具升级。
- **TOOL-06**：`kratos-kit` 是开发期外部 CLI，不属于项目依赖，不写入 `go.mod` / `mise.toml`；其版本由团队按发布版本统一管理。
- **TOOL-07**：项目元数据 `kratos-kit.toml` 由 kratos-kit 唯一写入，人和 agent 只读；通过 kratos-kit 命令变更项目结构与应用/组件，不手工编辑。
- **TOOL-08**：`api/**/*.pb.go`、`conf.pb.go`、`wire_gen.go` 与 sqlc/TS/OpenAPI 生成物均入库且禁止手改，通过 `make gen` 或 kratos-kit 命令重新生成。

## 3 CI 与质量门禁约束

- **CI-01**：`.github/workflows/ci.yml` 只调用 Makefile 目标；命令只保留 Makefile 一处事实源，YAML 只连 job/step/缓存。
- **CI-02**：生成物漂移检测通过 `make gen && git diff --exit-code` 实现，任何生成物差异阻断。

## 4 环境文件约束

- **ENV-01**：生产环境不提交 `.env` 文件；真实环境变量由部署平台或密钥管理注入进程环境。
- **ENV-02**：应用代码不读取 `.env` 文件。

## 5 协作约束

- **COLLAB-01**：`main` 分支受保护，禁止直接推送；改动走短生命周期分支（`feat/`、`fix/`、`docs/`、`refactor/`、`chore/`）。
- **COLLAB-02**：提交信息使用 Conventional Commits（`<type>(<scope>): <summary>`）。
- **COLLAB-03**：每个 PR 必须通过 `make ci` 与 `make test-integration`。