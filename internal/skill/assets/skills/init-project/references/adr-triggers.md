# ADR 触发条件、格式与模板

本文件供 init-project 判断何时需要 ADR、如何起草以及写入前确认。正式规则正文在生成项目的 `docs/agents/rules/adr.md`；两者保持一致。

## 触发条件

以下决策难以回退，必须在实施/生成前写入 ADR；agent 与评审据此判断，不凭个人偏好省略：

- **ADR-trigger-01**：应用拆分或合并（新增/合并 `app/*/*` 边界）必须写 ADR。
- **ADR-trigger-02**：应用层选择（`service` / `admin` / `interface` 的归属或变更）必须写 ADR。
- **ADR-trigger-03**：服务边界与调用关系（新增跨应用依赖、`depends_on` 变化）必须写 ADR。
- **ADR-trigger-04**：数据所有权变更（数据主题归属、跨服务数据访问）必须写 ADR。
- **ADR-trigger-05**：技术选型（框架、存储、消息、协议、外部依赖引入或替换）必须写 ADR。
- **ADR-trigger-06**：修改或取代既有已接受决策必须写新 ADR 并引用 `supersedes`。

访谈中命中至少一条时，为每个独立决策起草一份 ADR，向用户展示并取得明确确认；未命中的普通选择不强行写 ADR。

## 命名与位置

- 正式 ADR 位于 `<target>/docs/adr/<NNNN>-<slug>.md`：`NNNN` 为 4 位数字，`slug` 小写字母/数字与连字符（`^[a-z0-9]+(?:-[a-z0-9]+)*$`）。
- `id` 必须与文件名前缀的 4 位数字一致，且在项目内唯一；新增 ADR 取当前已用最大编号 + 1（从 `0001` 起），不要复用或改写已有编号。
- ADR 是消费者拥有的文件，不由 kit 生成；`project new` 不会覆盖/删除预置的 `docs/adr/*.md`。
- ADR 文件必须从第 1 行起是 YAML frontmatter（不能在前面放 HTML 注释或标题），闭合 `---` 后写自由 Markdown 正文。

## frontmatter 格式

最小字段（未知字段报错，`docs check --adr` 会校验）：

- 必填 `id`：4 位数字字符串，必须与文件名前缀一致。
- 必填 `title`：非空单行字符串。
- 必填 `status`：只能是 `proposed` / `accepted` / `superseded` / `deprecated`。
- 必填 `scope`：非空字符串数组，元素匹配 `^[A-Za-z0-9][A-Za-z0-9._-]*$`（如 `["fulfillment", "data"]`）。
- 可选 `supersedes`：4 位数字 ID 字符串数组；禁止自引用；只能引用目录中实际存在的正式 ADR；被取代的旧 ADR 保留原文，并按状态规则把旧 ADR 标记为 `superseded`（需用户确认后再改旧文件）。

YAML 支持子集：顶层标量、内联字符串数组 `[...]`、块列表（`- item`）、整行/行尾 `#` 注释、单/双引号标量与空数组；不支持嵌套 map/数组、多行标量、锚点/别名/标签。

## 正文结构与模板

正文按“背景与问题 / 决策 / 取舍 / 影响”组织，写清事实、选择与替代方案；不复制其他文档正文。模板与生成项目的 `docs/adr/_template.md` 一致：

```markdown
---
id: "0000"
title: "决策标题"
status: proposed
scope: ["scope"]
supersedes: []
---

## 背景与问题

需要说明的当前事实、约束与问题。

## 决策

明确、可判定的决策内容。

## 取舍

考虑过的替代方案及不选择的原因。

## 影响

受影响的模块、迁移或后续动作。
```

起草时把 `id` 换成选定的 4 位数字、`title`/`scope`/正文换成具体内容；`supersedes` 只在取代既有 ADR 时填写。状态默认 `proposed`；若用户明确确认决策已接受，可写 `accepted`，否则保持 `proposed`，不要擅自把旧决策标成 `superseded`。

## 写入前确认

- 先把完整草稿（文件名、frontmatter 与正文）展示给用户，说明触发条件与影响。
- 只有用户**明确确认**后才创建对应 ADR 文件；用户要求修改时先改草稿并重新展示确认；用户拒绝时不写入并记录未决。
- 未写入的 ADR 不得在 blueprint 的 `apps[].adrs` / `frontends[].adrs` 中引用。
- 写入后可运行 `kratos-kit docs check --adr --json --adr-dir <target>/docs/adr` 校验 frontmatter；失败时按错误定位修正或询问用户，不静默忽略。
