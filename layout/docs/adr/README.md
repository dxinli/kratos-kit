# ADR

项目决策记录：记录难以回退的架构/工程决策及取舍，需要时新增；触发条件、格式与状态见
[`docs/agents/rules/adr.md`](../agents/rules/adr.md)，设计背景与当前事实在 `docs/spec/`，
规范约束在 `docs/agents/rules/`。

正式 ADR 命名为 `docs/adr/<4 位数字>-<slug>.md`，首行提供最小 YAML frontmatter（`id`、`title`、
`status`、`scope`，可选 `supersedes`），正文自由；模板见 [`_template.md`](./_template.md)（模板不视为正式 ADR）。
缺少 frontmatter 的自由格式文档不会被 ADR 检查当作正式 ADR。
