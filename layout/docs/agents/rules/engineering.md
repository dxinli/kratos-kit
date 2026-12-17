# 工程与协作约束

本文件是 Makefile、工具链、CI 门禁、环境文件与协作文档约束的唯一正文。流程背景与工具链全貌见
[`docs/spec/project-management.md`](../../spec/project-management.md)。

条目编号稳定，评审与 agent 输出可直接引用；每条约束只表达一个断言。理由与机制说明放在设计文档或 ADR；
“检查”只列真实存在的门禁。

## 1 Makefile 构建约束

- **MAKE-01**：同一份规则文件在两个上下文解析（根与单元）；单元上下文没有 `tools.mk`，单元规则的子进程不得假设 mise 工具或 `protoc-gen-es` 在 PATH。
- **MAKE-02**：规则文件不自包含：`common.mk` 必须由编排器 `include`；规则文件头部不得写 `ROOT_DIR` 推导或 `include common`。
- **MAKE-03**：规则文件依赖关系由编排层通过 `include` 顺序固定：`Makefile` 固定 `common → tools → golang → gen → deploy → check`；`Makefile.svc` 固定 `common → golang → deploy`。
- **MAKE-04**：include 路径一律绝对（从 `ROOT_DIR` 出发）；唯一允许相对路径的是 app Makefile 的 `include ../../../Makefile.svc`。
- **MAKE-05**：单元命令只定义在规则文件的模式目标（`.%`）中，`Makefile.svc` 分发时匹配（如 `.orders`），不定义显式目标。
- **MAKE-06**：根侧命令不用相对路径：`go.lint`、`cover`、`tidy` 都从根跑。
- **MAKE-07**：通用行为定义在 `common.mk`。
- **MAKE-08**：禁止反向引用根：`$(MAKE) -C $(ROOT_DIR) <目标>` 不出现在分发链上。
- **MAKE-09**：每个变量只许一个定义；新增变量前先 grep 全仓确认无重复；`?=` 允许命令行覆盖，`:=` 定义即终值。
- **MAKE-10**：`APPS` 只影响 `go.build` 聚合；其它命令必须全量遍历 `UNITS`。
- **MAKE-11**：新增编排层或规则文件时，其 `include` 路径与顺序参照 `Makefile` 与 `Makefile.svc`。
- **MAKE-12**：加单元：建 `app/<layer>/<svc>/`，Makefile 一行 include；目标零改动（模式匹配）。
- **MAKE-13**：加单元命令：写规则文件的模式目标，`Makefile.svc` 加一行分发。
- **MAKE-14**：加根目标：规则文件先行，根 Makefile 一行转发 + `##` 帮助注释。
- **MAKE-15**：单元个性化目标写在 app Makefile 的 include 之前（include 之前的赋值/目标生效）。

## 2 工具链约束

- **TOOL-01**：版本号只许出现在四个版本事实源（`go.mod` 的 `toolchain` 行与 `tool` 指令、`mise.toml`、`clients/packages/types/package.json` + `pnpm-lock.yaml`）；YAML、文档、README 禁止另写版本号。
- **TOOL-02**：Go 版本由 `go.mod` 的 `toolchain` 行管理，由 Go 自身按 `go.mod` 自动选择。
- **TOOL-03**：Go 生成工具由 `go.mod` 的 `tool` 指令管理，一律通过 `go tool <name>` 调用。
- **TOOL-04**：生成器与 linter（buf、openapi 生成器、golangci-lint、shellcheck 等）由 `mise.toml` 管理；只改 `mise.toml` 一处，本地重跑 `make setup` 生效。
- **TOOL-05**：Node 与 pnpm 版本（`engines.node` / `packageManager`）及 JS 依赖（含 TS 生成器）由 `clients/packages/types/package.json` + `pnpm-lock.yaml` 管理；只改 `package.json`，重跑 `pnpm install` 后 `make gen`。
- **TOOL-06**：前置工具 Go、mise、Node、pnpm 由用户安装并在 `PATH` 中，本仓库不自动安装；`make setup` 在上述工具就绪时从零装到可构建、可生成且幂等；安装编排在 `script/make-rules/tools.mk` 的 `tools.install`（Go modules、`mise install`、pnpm 依赖），根 `Makefile` 与 CI 都调用它；本地 `.env.dev` 由 Make 的 `deploy.env.init` 从 `.env.example` 初始化，不放进 `tools.install`。
- **TOOL-07**：CI 与本地同一事实源（mise-action 读 `mise.toml` / setup-go 读 `go.mod` / setup-node 与 pnpm action 读 `types/package.json`），禁止在 workflow YAML 另写版本号。
- **TOOL-08**：Go 工具（wire、proto 插件、组件声明的 sqlc / goose）一律经 `go tool` 从 `go.mod` 的 `tool` 指令取版本；CI 不通过 mise 另行安装；组件工具随 `app component add` 写入 `go.mod`。
- **TOOL-09**：Go 工具升级：`go get -tool <pkg>@<version>` → `make gen` → 提交 `go.mod`/`go.sum` 与生成物，逐个工具升级。
- **TOOL-10**：新增工具不改脚本与 Makefile：从各自事实源解析，自动纳入。
- **TOOL-11**：`kratos-kit` 是开发期外部 CLI，不属于项目依赖，不写入 `go.mod` / `mise.toml`；其版本由团队按发布版本统一管理。
- **TOOL-12**：项目元数据 `kratos-kit.toml` 由 kratos-kit 唯一写入，人和 agent 只读；通过 kratos-kit 命令变更项目结构与应用/组件，不手工编辑。
- **TOOL-13**：除 API 生成物（见 API-gen-01）外，`conf.pb.go`、`wire_gen.go`、sqlc/TS/OpenAPI 生成物同样入库且禁止手改，通过 `make gen` 或 kratos-kit 命令重新生成。

## 3 CI 与质量门禁约束

- **CI-01**：`.github/workflows/ci.yml` 只调用 Makefile 目标；命令只保留 Makefile 一处事实源，YAML 只连 job/step/缓存。
- **CI-02**：`gates` job 跑 `make ci`，顺序固定：build → vet → lint → shellcheck → test → 生成物漂移 → buf-breaking → compose-config。
- **CI-03**：CI 两个 job 均用 `ENV=ci` 与入库的 `.env.ci`；`integration` job 复用同一份 compose 跑 `make test-integration`。
- **CI-04**：生成物漂移检测通过 `make gen && git diff --exit-code` 实现，任何生成物差异阻断。
- **CI-05**：`make lint` 包含 golangci-lint、跨服务边界检查与 shellcheck；`make buf-breaking` 对比基线（PR 为 base 提交、push 为推送前的提交，本地默认 main）并排除 imports。

## 4 环境文件约束

- **ENV-01**：本地环境变量来自项目根 `.env.<env>`，由 `ENV`（默认 `dev`）选择；每行 `KEY=VALUE`，`#` 开头为注释。
- **ENV-02**：`make setup` 由 `deploy.env.init` 从 `.env.example` 生成 `.env.dev`，已存在时不覆盖。
- **ENV-03**：`script/deploy.sh` 在 `run` / `migrate` / `test-integration` 前加载并导出 `.env.<env>` 全部变量；shell/命令行已设置的变量优先。
- **ENV-04**：生产环境不提交 `.env` 文件；真实环境变量由部署平台或密钥管理注入进程环境。
- **ENV-05**：CI 固定使用入库的 `.env.ci`（`ENV=ci`）。
- **ENV-06**：应用代码不读取 `.env` 文件。

## 5 协作与文档约束

- **DOC-01**：设计/流程事实变更先更新 `docs/spec/`，约束变更先更新 `docs/agents/rules/`，再改代码；只改代码不改文档的 PR 视为不完整。
- **DOC-02**：同一条规则只在 `docs/agents/rules/` 维护一次；设计文档只讲机制与落点并链接 rules，不复制规则正文。
- **DOC-03**：设计文档写“当前事实与设计”，使用陈述句，每节链接唯一事实源（代码、Makefile、配置、规则）；不复制工具版本号与完整命令清单。
- **DOC-04**：每份设计文档开头必须说明“何时读 / 何时改”。
- **DOC-05**：新增或修改 rule 必须是一条可判定断言 + 作用范围，并在存在自动化门禁时标注真实检查方式；理由放设计文档或 ADR。
- **DOC-06**：规则编号稳定；保留已有 `API-*` 编号不重排，新条目按领域前缀编号（`ARCH-`、`CFG-`、`TEST-`、`MAKE-`、`TOOL-`、`CI-`、`ENV-`、`DOC-`、`COLLAB-`）。
- **DOC-07**：布局/架构级且难以回退的决策写 `docs/adr/`；术语变更只改 `GLOSSARY.md`；禁止同义异名。
- **DOC-08**：`docs/spec/` 中的设计文档是项目当前设计基线；项目特有事实追加到 `docs/spec/` 的项目补充小节或新规格文件，不改写已有设计语义。
- **COLLAB-01**：`main` 分支受保护，禁止直接推送；改动走短生命周期分支（`feat/`、`fix/`、`docs/`、`refactor/`、`chore/`）。
- **COLLAB-02**：提交信息使用 Conventional Commits（`<type>(<scope>): <summary>`）。
- **COLLAB-03**：每个 PR 必须通过 `make ci` 与 `make test-integration`。
- **COLLAB-04**：团队特有审批、发布节奏与分支例外由项目在补充规则中定义。
