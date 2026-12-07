# Spec 001：`new` 与项目骨架

> 范围：`kratos-kit new` 命令、最小 layout 的生成规则。  
> 不含 `app`、`gen data`、`gen api`。  
> 上游：`code-gen/REQUIREMENTS.md`、`code-gen/CLAUDE.md`、`kit/GLOSSARY.md`。

## Problem Statement

新建一个 Kratos monorepo 时，只能手工复制 layout 仓库，再逐个文件替换模块路径、项目名和环境变量前缀，并删除示例应用、proto 生成物、Compose 片段和本地构建产物。步骤多、容易漏，layout 更新后也无法保证新项目可复现；复制完成后还经常残留 `LAYOUT_` 前缀或示例服务名。

开发者需要一条可复现的命令，从指定 layout（本地路径或 git ref）生成一个干净的最小项目骨架：模块路径、项目名、环境前缀已经改写，`api/`、`app/`、`deploy/compose/services/` 为空，后续 `app` / `gen` 可以直接在其中工作。

## Solution

提供 `kratos-kit new`：读取 layout 的 tracked 文件，按固定规则排除示例与生成物，重写模块路径、项目名、环境前缀，创建三个空目录，并输出生成摘要。

命令形态：

```text
kratos-kit new <dir> --layout <path|url> [--ref <ref>] --module <path> [--name <project>] [--env-prefix <PREFIX>]
```

- 本地 layout 使用工作区的 tracked 文件，方便模板作者未提交即可验证。
- git URL 使用指定 ref 的 tracked 文件，保证可复现。
- `new` 只生成项目骨架；不执行 `git init`，不执行 `make setup` / `make gen`，不写入任何应用骨架或 Compose 片段。
- 目标目录必须为空（或只含 `.git`），避免覆盖已有工作。

## User Stories

1. 作为刚启动新项目的开发者，我希望用一条命令从 layout 生成项目骨架，以便不再手工复制和替换文件。
2. 作为开发者，我希望 layout 可以是本地路径，以便在模板尚未提交时先验证生成结果。
3. 作为开发者，我希望 layout 可以是 git URL 并指定 ref，以便新项目可复现到某个分支、标签或提交。
4. 作为开发者，我希望 `--ref` 只对 git URL 生效，以便不会误以为本地 layout 被切换了版本。
5. 作为开发者，我希望模块路径在 `go.mod`、Go import、proto `go_package` 和脚本中一起被改写，以便生成的项目可以直接编译。
6. 作为开发者，我希望脚本里的正则转义模块路径也被改写，以便 boundary check 不会继续匹配模板仓库。
7. 作为开发者，我希望项目名在 README 标题、agent 入口和配置标识中被改写，以便生成的项目不再自称模板名。
8. 作为开发者，我希望 `layout-dev`、`layout_test`、`layout-api`、`@layout/types` 这类派生标识被改写，以便 Compose、数据库名和 npm scope 都属于新项目。
9. 作为开发者，我希望 `LAYOUT_` 环境前缀被替换，以便新项目不会继续读取模板的环境变量。
10. 作为开发者，我希望通用英文里的 “layout”（如 “Kratos layout”）不被误改，以便文档语义保持正确。
11. 作为开发者，我希望 `app/`、`api/`、`deploy/compose/services/` 下的示例内容不被复制，以便新项目从最小骨架开始。
12. 作为开发者，我希望上述三个目录以空目录形式存在，以便后续 `app` / `gen` 有确定的落点。
13. 作为开发者，我希望 `*.pb.go`、TS 生成物和 OpenAPI 产物不被复制，以便不会带入模板仓库的过期生成代码。
14. 作为开发者，我希望 `_output/`、`.tmp/` 不被复制，以便本地构建垃圾不会进入新项目。
15. 作为开发者，我希望目标目录非空时被拒绝，以便不会覆盖已有项目。
16. 作为开发者，我希望目标目录只含 `.git` 时被允许，以便可以先 `git init` 再生成。
17. 作为开发者，我希望 `new` 不自动 `git init`，以便仓库初始化方式由我决定。
18. 作为开发者，我希望 `new` 不自动执行 `make setup` / `make gen`，以便生成阶段没有隐藏副作用。
19. 作为开发者，我希望 `--name` 默认取目标目录名，以便常见情况下不用额外传参。
20. 作为开发者，我希望 `--env-prefix` 默认由项目名大写得到，以便常见情况下不用额外传参。
21. 作为开发者，我希望项目名中的 `-` 在默认环境前缀里变成 `_`，以便得到合法的环境变量前缀。
22. 作为开发者，我希望无效的 module path、项目名或环境前缀在写文件前报错，以便不会留下半成品。
23. 作为开发者，我希望本地 layout 必须是 git 工作树根目录，以便 tracked 文件列表与模块信息稳定。
24. 作为开发者，我希望本地 layout 的未提交修改被采用，以便模板作者可以边改边验证。
25. 作为开发者，我希望本地 layout 中已删除的 tracked 文件被跳过并提示，以便重构中的模板仍可生成。
26. 作为开发者，我希望未 tracked 的模板文件被提示不会被复制，以便不会误以为它们已进入生成结果。
27. 作为开发者，我希望 git URL 的临时克隆在成功或失败后都被清理，以便不在磁盘留下副本。
28. 作为模板维护者，我希望文件权限和符号链接被保留，以便脚本仍可执行、链接仍有效。
29. 作为模板维护者，我希望二进制文件按字节原样复制，以便图片或字体不被文本替换破坏。
30. 作为模板维护者，我希望行尾保持不变，以便不会产生整文件 diff。
31. 作为模板维护者，我希望 `tools/kratos-kit/templates/` 在 tracked 时被原样复制，以便后续 `app` / `gen` 能使用模板。
32. 作为后续 `app` / `gen` 命令的开发者，我希望 `new` 不解析模板语义、不生成应用文件，以便命令职责保持单一。
33. 作为测试作者，我希望通过 CLI 参数、输出和目标目录观察行为，以便测试不依赖内部函数。
34. 作为测试作者，我希望 git URL 场景用本地 `file://` 仓库覆盖，以便测试不需要网络。
35. 作为开发者，我希望生成结束后看到来源、目标、复制数量、改写数量和空目录列表，以便确认执行结果。
36. 作为开发者，我希望错误信息明确指出出错的 flag、路径或 git ref，以便快速修正。
37. 作为开发者，我希望目标目录位于 layout 内部时被拒绝，以便避免自复制和递归扫描。
38. 作为开发者，我希望同一命令既适用于带示例实现的 layout，也适用于已经最小化的 layout，以便模板演进不破坏工具。

## Implementation Decisions

### 1. 命令归属与契约

- 工具模块为 `github.com/dxinli/kratos-kit`，CLI 使用 `cobra` + `pflag`。
- `new` 是根命令的子命令，接收一个位置参数 `<dir>`；`--layout`、`--module` 必填。
- `--name` 默认取目标目录的 basename；`--env-prefix` 默认取项目名大写，并把 `-` 替换为 `_`。
- `--ref` 只允许与 git URL 搭配；本地路径 + `--ref` 直接报错，不静默忽略。
- `new` 不提供 `--dry-run` / `--check`；这两个开关属于 `gen data` / `gen api`。
- 参数与 flag 校验全部在创建目标目录前完成。

### 2. 组件划分

实现拆成五个职责，不跨命令复用：

- **CLI 根与 `new` 命令**：解析参数、串联流程、输出摘要、返回退出码。
- **layout 源**：把本地路径或 git URL 解析成“有序的 tracked 文件条目 + 清理函数”。条目包含相对路径、文件模式和内容来源。
- **骨架规划**：目标目录校验、排除规则、空目录列表。
- **文本重写**：从 layout 读取源 module / name / env prefix，计算目标身份，执行单次、非级联替换。
- **复制与报告**：按条目写文件、保留模式与符号链接、统计数量、输出警告与摘要。

`new` 不读取 `data/`、`biz/`、`service/` 的语义，也不依赖 `app` / `gen` 的模板内容。

### 3. Layout 源与 tracked 文件

- 本地 layout：
  - 必须是 git 工作树根目录（`git rev-parse --show-toplevel` 等于该目录的绝对路径），否则报错。
  - 用 `git ls-files -s -z` 枚举 tracked 条目；按工作区当前内容读取。
  - 未提交的修改会被采用；tracked 但工作区已删除的条目跳过并给出警告。
  - `git ls-files --others --exclude-standard` 列出未 tracked 且未忽略的文件，只提示、不复制。
- git URL：
  - 先把 layout 克隆到系统临时目录；克隆必须完整，不假设 ref 在当前浅克隆中可见。
  - `--ref` 为空时使用克隆后的默认 HEAD；非空时 checkout 到该 ref，并验证其可解析为 commit。
  - 克隆完成后同样用 `git ls-files -s -z` 枚举；临时目录在成功和失败路径都清理。
- 两者都要求 `git` 可执行；缺失时在流程开始时给出明确错误。
- 条目按路径排序，保证输出顺序和 golden 测试稳定。
- 文件模式：
  - `100644` 写为普通文件；`100755` 保留可执行位。
  - `120000` 写为符号链接，链接目标取 blob 内容。
  - `160000`（gitlink / submodule）跳过并警告；v1 不递归 submodule。
- 不使用 GitHub API、tarball 或内嵌模板；git URL 的语义由 `git` 决定。

### 4. 目标目录校验

- `<dir>` 不存在：允许，创建目标及其父目录。
- `<dir>` 存在且是普通目录：只允许为空，或只包含一个 `.git` 条目；其他任何条目都报错并列出。
- `<dir>` 存在且是文件：报错。
- `.git` 存在时保留不动；`new` 不执行 `git init`，也不修改 `.git`。
- 目标目录位于 layout 目录内部时拒绝，避免把 layout 复制进自身。
- 校验失败时不在目标目录写入任何内容。

### 5. 排除规则与空目录

按 git 的相对路径匹配，使用 `/` 分隔：

- 目录前缀：`.git/`、`_output/`、`.tmp/`、`app/`、`api/`、`deploy/compose/services/`
- 任意层级后缀：`*.pb.go`
- 目录前缀：`clients/packages/types/src/gen/`
- 精确路径：`docs/openapi/openapi.yaml`

排除后创建三个空目录：`api/`、`app/`、`deploy/compose/services/`。

- 不创建 `.gitkeep` 或其他占位文件；目录必须为空。
- `api/` 和 `app/` 只在顶层创建，不预建 `service/`、`interface/` 子目录。
- `tools/kratos-kit/templates/` 不特殊生成：它在 layout 中 tracked 时按普通文件复制，缺失时不报错。
- 排除先于文件存在性检查；因此被排除目录中已删除的 tracked 文件不会产生警告。

### 6. 源身份与目标身份

- **源 module**：layout 根目录 `go.mod` 的 `module` 指令；缺失或无法解析时报错。
- **源项目名**：源 module 路径的最后一段；若最后一段是 `/vN` 版本后缀，则取前一段。
- **源环境前缀**：源项目名转大写，非字母数字字符替换为 `_`。例如 `my-layout` → `MY_LAYOUT`。
- **目标项目名**：`--name`，或目标目录 basename。
- **目标环境前缀**：`--env-prefix`，或目标项目名大写并把 `-` 替换为 `_`。
- 校验：
  - module path 使用 Go module path 规则校验，不能为空、不能以 `/` 结尾。
  - 项目名必须匹配 `^[a-z][a-z0-9-]*$`；默认目录名不合法时报错并提示传 `--name`。
  - 环境前缀必须匹配 `^[A-Z][A-Z0-9_]*$`，且不能以 `_` 结尾。
- 以上校验在写文件前完成。

### 7. 重写规则

对每个复制出的文本文件执行以下替换。替换必须是**单次扫描、非级联**的：从左到右匹配原文，选中规则后写入替换结果并跳过该段，替换结果不再参与后续匹配。这样目标 token 包含源 token 时（例如源 `layout`、目标 `layout-pro`）不会被二次改写。

按优先级从长到短：

1. **模块路径字面量**：源 module → 目标 module。
2. **模块路径正则转义形式**：`regexp.QuoteMeta(源 module)` → `regexp.QuoteMeta(目标 module)`，用于 shell / 正则中的 `github\.com/...`。
3. **环境前缀**：`源前缀 + "_"` → `目标前缀 + "_"`。
4. **派生项目名标识**：
   - `源名 + "-"` → `目标名 + "-"`
   - `源名 + "_"` → `目标名 + "_"`
   - `源名 + "/"` → `目标名 + "/"`
   - `"@" + 源名 + "/"` → `"@" + 目标名 + "/"`
5. **身份位置的裸项目名**：
   - Markdown ATX 标题行，整行标题文本恰好等于源名（如 `# layout`）→ 替换标题文本。
   - 行内代码 span 的内容恰好等于源名（如 `` `layout` ``）→ 只替换 span 内容，保留反引号。

不替换：

- 普通正文中的 “Kratos layout” 等通用英文。
- `kratos-layout`、`go-project-layout` 等包含连字符的框架名。
- 文件或目录名；v1 只改内容，不改路径。
- 符号链接目标。
- 二进制内容。

模板约定：项目自身身份必须写在 Markdown 标题或行内代码 span 中；普通正文里的 “layout” 视为通用词，不改写。模板维护者需要遵守该约定，否则新项目的文档可能仍显示模板名。

### 8. 文本判定与文件元数据

- 读取完整文件；若前 8 KiB 含 NUL 字节，或内容不是合法 UTF-8，则视为二进制，按字节原样复制。
- 文本文件按上述规则改写；行尾（LF/CRLF）保持不变，不做行尾归一化。
- 普通文件权限至少保留可执行位；其余权限按创建时的默认值写入。
- 符号链接保留链接关系，不跟随目标。
- 文件写入顺序与枚举顺序一致，便于定位失败点。

### 9. 错误、警告与输出

- 运行时错误：单行可操作信息，指出出错的 flag、路径、layout 或 ref；非零退出。
- 用法错误：由 cobra 输出 usage；运行时错误不重复打印 usage。
- 警告写入 stderr，不改变退出码：
  - 本地 layout 中未 tracked 的文件不会被复制；
  - tracked 但工作区已删除的文件被跳过；
  - gitlink / submodule 被跳过。
- 成功摘要写入 stdout，至少包含：
  - layout 来源与 ref（本地则标明 local）；
  - 目标目录；
  - 复制文件数、改写文件数；
  - 创建的空目录；
  - 建议的下一步（如 `cd <dir>`、`make setup`、`make gen`）。
- 不要求彩色输出；摘要不包含每个文件的完整清单。

### 10. 依赖与约束

- CLI 使用 `cobra` + `pflag`；module path 校验可使用 `golang.org/x/mod/module`；其余用标准库。
- 依赖外部 `git` 可执行文件；不引入 Go git 库。
- v1 不提供默认 layout URL；`--layout` 为空直接报错。
- `new` 不写 `app/`、`api/`、`deploy/compose/services/` 下的任何文件；这三个目录只以空目录存在。
- 不写 ADR；需求变化先改 `REQUIREMENTS.md`，再改本 spec。

## Testing Decisions

### 测试 seam

唯一的测试 seam 是 CLI 的 `Execute(args)` 边界：测试只通过参数、stdout / stderr、退出码和目标目录观察行为。测试不直接调用内部函数，不 mock 文件系统，也不 mock git。

- 好处：覆盖 flag 解析、layout 解析、排除、复制、重写、空目录和错误处理的完整链路。
- 远程场景通过本地 `file://` 仓库覆盖，不访问网络。
- 内部重写逻辑不单独暴露 API；如果后续需要表驱动细测，也只通过 CLI 构造对应 fixture。

### Fixture 与 golden

- fixture layout 存放在 `testdata` 的普通目录中；测试开始时复制到临时目录，执行 `git init`、`git add`、`git commit`，再作为本地或 `file://` layout 使用。
- fixture 至少覆盖：
  - `go.mod`、README 标题、AGENTS 行内代码 span；
  - Compose 项目名 / 数据库名、buf OpenAPI title、npm scope；
  - shell 脚本中的正则转义模块路径；
  - 可执行脚本、符号链接、含 NUL 的二进制文件；
  - `app/`、`api/`、`deploy/compose/services/`、`*.pb.go`、TS gen、OpenAPI、`_output/`、`.tmp/` 中的排除项；
  - `tools/kratos-kit/templates/`；
  - 一段包含 “Kratos layout” 的普通正文，断言不被改写。
- golden 断言目标目录的文件树、文本内容、文件模式和符号链接；错误场景断言退出码与 stderr 关键片段。
- golden 更新使用测试内的 `-update` flag；默认只比较，不写文件。

### 必测场景

1. 本地 layout happy path：模块、项目名、环境前缀、派生标识全部改写；排除项不存在；三个空目录存在；模板被复制。
2. 未提交修改：本地 layout 修改 tracked 文件但不提交，生成结果采用修改后的内容。
3. 已删除 tracked 文件：跳过并警告，命令成功。
4. 未 tracked 文件：不复制并警告。
5. 目标目录只含 `.git`：允许，`.git` 保持不变。
6. 目标目录非空、目标是文件、目标位于 layout 内：均报错，且不写入目标。
7. `--ref` 搭配本地路径：报错。
8. 无效 module path、项目名、环境前缀：写文件前报错。
9. layout 缺少 `go.mod`、`go.mod` 无 `module`、layout 不是 git 工作树根目录：均报错。
10. git URL + 分支 / 标签 / commit：生成对应 ref 的内容；不存在的 ref 报错。
11. 源名与目标名相同、源 module 与目标 module 相同：执行成功，内容保持不变。
12. 目标名包含源名（如源 `layout`、目标 `layout-pro`）：不出现 `layout-pro-pro` 等级联替换。
13. 二进制文件与 CRLF 文件：二进制逐字节不变；CRLF 保持不变。
14. 可执行文件与符号链接：模式与链接关系保留。

### 集成检查

- 在生成的 fixture 项目上运行 `go build ./...`（fixture 只依赖标准库）；`go` 不存在时跳过。
- 不运行 `make gen` / `make setup`：生成阶段不假设工具链已安装。
- 二次执行同一目标：因目标非空而失败；`new` 不是幂等命令，测试明确这一行为。

### 先例

- 仓库现有 Go 测试使用标准 `testing` + `testdata` + `t.TempDir`；本 spec 沿用，不引入测试框架。
- 错误断言只匹配关键子串，不锁定完整文案，避免文案调整导致无关失败。

## Out of Scope

- `app`、`gen data`、`gen api` 的实现与模板内容。
- 默认 layout URL、内嵌 layout、从 GitHub API 下载 tarball。
- 对 layout 剩余文件做语义清理（例如删除文档中的示例服务引用）；这属于 layout 仓库的维护责任。
- 文件 / 目录改名、模板变量语法、条件文件、per-file 排除配置。
- git submodule 递归、git LFS 特殊处理。
- `git init`、`make setup`、`make gen`、CI 接入。
- 失败时的原子回滚；校验错误保证不写入，执行期 I/O 错误允许留下部分产物并明确报告。
- ADR 与 issue 流程。

## Further Notes

- 本 spec 是 `REQUIREMENTS.md` §3.1 的实现切片；命令语法、排除清单、空目录约定以 `REQUIREMENTS.md` 为准。若实现中发现需求缺口，先改需求，再改本 spec，最后改代码。
- layout 仓库需要满足三个前提，`new` 才能产出可用的最小项目：
  1. 排除 `app/`、`api/`、`deploy/compose/services/`、生成物后，剩余根配置（尤其是 `buf.gen.yaml` 的输入与 `types`）必须与空目录自洽；示例服务相关引用应放在被排除路径内或由 layout 自行清理。
  2. `tools/kratos-kit/templates/` 必须 tracked；`new` 只复制，不生成。
  3. 项目身份写在 Markdown 标题或行内代码 span 中，环境前缀等于项目名大写；否则重写规则不会命中。
- 选择“本地用工作区、远程用 ref”的原因：模板作者需要未提交即可验证；使用方需要可复现的 ref。
- 选择单次非级联替换的原因：目标身份可能包含源身份（例如 `layout` → `layout-pro`），级联替换会破坏模块路径和派生标识。
- 选择只改写“标题 / 行内代码 span”中的裸项目名，而不是全文替换：避免把 “Kratos layout” 这类框架术语改成新项目名。
- v1 不引入 layout manifest；如果后续需要路径改名、条件文件或自定义变量，再评估 manifest，不把启发式继续堆在 `new` 里。
