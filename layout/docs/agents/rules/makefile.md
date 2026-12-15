# Makefile 构建规范

## 1. 两个解析上下文

同一份规则文件在两处被解析，变量可见性不同：

| 上下文 | 入口 | 活着的规则 |
|---|---|---|
| 根（仓库根跑 make） | 根 Makefile include 全部 | Makefile.svc 之外全部 |
| 单元（`app/<layer>/<svc>`） | app Makefile 只 include `../../../Makefile.svc` | Makefile.svc 的目标 + 它 include 进来的 `go.X.%` / `deploy.migrate.%` |

单元上下文**没有 tools.mk**：单元规则的子进程不能假设 mise 工具或 protoc-gen-es 在 PATH。

## 2. include 纪律

- 规则文件**不自包含**：`common.mk` 必须由编排器 `include`；规则文件头部不得写 `ROOT_DIR` 推导或 `include common`——重复解析与双包含都会引入噪声
- 规则文件的**依赖关系**由编排层通过 `include` 顺序固定;
  - `Makefile` 固定顺序：`common → tools → golang → gen → deploy → check`（deploy 在 check 前：check.ci 依赖 deploy.compose-config）
  - `Makefile.svc` 固定顺序：`common → golang → deploy`
- 新增编排层或规则文件时，其 `include` 路径与顺序参照 `Makefile` 与 `Makefile.svc`
- include 路径一律绝对（从 ROOT_DIR 出发）：GNU make 的 include 相对**进程 cwd** 解析，不是相对被 include 文件；Makefile.svc 内写相对路径必然错。
- 唯一允许相对路径的是 app Makefile 那一行：`include ../../../Makefile.svc`（深度固定三层，含 layer）。

## 3. 命令与分发的归属

- 单元命令只定义在**规则文件的模式目标（Pattern Target）**(.%)中，`Makefile.svc` 分发时匹配(.orders)，不定义显式目标（Explicit Target）。
- 根侧命令不用相对路径：`go.lint`、cover、tidy 都从根跑

## 4. 单源纪律

- 通用行为定义在 `common.mk`
- **禁止反向引用根**：`$(MAKE) -C $(ROOT_DIR) <目标>` 不出现在分发链上。
- 每个变量只许一个定义；新增变量前先 grep 全仓确认无重复。`?=` 允许命令行覆盖，`:=` 定义即终值。
- `APPS` 只影响 `go.build` 聚合；其它命令必须**全量遍历** `UNITS`。

## 5. 新增与修改

- 加单元：建 `app/<layer>/<svc>/`，Makefile 一行 include；目标零改动（模式匹配）。
- 加单元命令：写规则文件的模式目标，Makefile.svc 加一行分发。
- 加根目标：规则文件先行，根 Makefile 一行转发 + `##` 帮助注释。
- 单元个性化目标：写在 app Makefile 的 include 之前（include 之前的赋值/目标生效）。
