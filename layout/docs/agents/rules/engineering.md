# 工程与协作约束

本文件是 Makefile、工具链、CI、环境文件与协作约束的唯一正文；条目编号稳定，供评审与 agent 引用。协作约定（COLLAB-*）为初始默认约定，可由消费者按项目实际调整；调整后仍以本文件为唯一事实源。设计背景与工具链全貌见
[`docs/spec/project-management.md`](../../spec/project-management.md) 与 `docs/adr/`。

## 1 Makefile 构建约束

- **MAKE-01**：同一份规则文件在两个上下文解析（根与单元）；单元上下文没有 `tools.mk`，单元规则中的命令不得依赖根上下文安装的工具。
- **MAKE-02**：规则文件不自包含：`common.mk` 由编排器 `include`；规则文件不得自行推导 `ROOT_DIR` 或 `include common`。
- **MAKE-03**：规则文件之间的依赖由编排层通过 `include` 顺序固定：`Makefile` 为 `common → tools → golang → gen → deploy → check`，`Makefile.svc` 为 `common → golang → deploy`。
- **MAKE-04**：include 路径一律绝对（从 `ROOT_DIR` 出发）；唯一例外是 app 的 `Makefile` 用相对路径 `include ../../../Makefile.svc`。
- **MAKE-05**：单元命令只定义在规则文件的模式目标（`.%`）中，由 `Makefile.svc` 按单元名运行（如 `.orders`），不定义显式单元目标。
- **MAKE-06**：根侧命令不以子目录为工作目录执行。
- **MAKE-07**：分发链禁止通过子 make 反向进入根目录执行目标。
- **MAKE-08**：加单元命令：写规则文件的模式目标，`Makefile.svc` 加一行分发。

## 2 工具链约束

- **TOOL-01**：工具版本号只允许出现在对应版本事实源（`go.mod`、`mise.toml`、`clients/packages/types/package.json`、`pnpm-lock.yaml`）；YAML、文档与 README 禁止另写版本号。
- **TOOL-02**：Go 工具由 `go.mod` 管理，一律通过 `go tool <name>` 调用。
- **TOOL-03**：非 Go 工具由 `mise.toml` 管理；版本变更只改对应事实源，本地重新运行 `make setup` 生效。
- **TOOL-04**：Node、pnpm 版本与 JS 依赖由 `clients/packages/types/package.json` 与 `pnpm-lock.yaml` 管理；依赖变更后重新安装依赖再生成。
- **TOOL-05**：Go 工具升级须同步更新 `go.mod` / `go.sum` 与受影响的生成物，并逐个工具升级。
- **TOOL-06**：`kratos-kit` 是开发期外部 CLI，不属于项目依赖，不写入 `go.mod` 或 `mise.toml`；其版本由团队统一管理。
- **TOOL-07**：项目元数据 `kratos-kit.toml` 由 kratos-kit 唯一写入，人和 agent 只读；项目结构、应用与组件只通过 kratos-kit 命令变更。
- **TOOL-08**：生成物均入库且禁止手改；生成物清单与重新生成方式以对应生成工具与 Makefile 为准。

## 3 CI 与质量门禁约束

- **CI-01**：CI workflow 只调用 Makefile 目标，不直接编写构建、生成或测试命令；YAML 只负责 job、step、缓存与调用。
- **CI-02**：生成物必须处于无漂移状态，任何生成物差异均阻断。

## 4 环境文件约束

- **ENV-01**：生产环境的 `.env` 文件不入库；真实环境变量由部署平台或密钥管理注入进程环境。
- **ENV-02**：应用代码不读取 `.env` 文件。

## 5 协作约束

- **COLLAB-01**：`main` 分支受保护，禁止直接推送；改动走短生命周期分支，分支类型使用 `feat/`、`fix/`、`docs/`、`refactor/`、`chore/`。
- **COLLAB-02**：提交信息使用 Conventional Commits（`<type>(<scope>): <summary>`）。
- **COLLAB-03**：每个 PR 必须通过 `make ci` 与 `make test-integration`。
