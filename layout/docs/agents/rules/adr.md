# ADR 规则

本文件是决策记录（ADR）的触发条件、格式与状态约束的唯一正文；设计背景与当前事实见
[`docs/spec/architecture.md`](../../spec/architecture.md)、[`docs/spec/project-management.md`](../../spec/project-management.md) 与 `docs/adr/`。

## 1 触发条件

以下决策难以回退，必须在实施前写入 ADR；agent 与评审据此判断，不凭个人偏好省略：

- **ADR-trigger-01**：应用拆分或合并（新增/合并 `app/*/*` 边界）必须写 ADR。
- **ADR-trigger-02**：应用层选择（`service` / `admin` / `interface` 的归属或变更）必须写 ADR。
- **ADR-trigger-03**：服务边界与调用关系（新增跨应用依赖、`depends_on` 变化）必须写 ADR。
- **ADR-trigger-04**：数据所有权变更（数据主题归属、跨服务数据访问）必须写 ADR。
- **ADR-trigger-05**：技术选型（框架、存储、消息、协议、外部依赖引入或替换）必须写 ADR。
- **ADR-trigger-06**：修改或取代既有已接受决策必须写新 ADR 并引用 `supersedes`。

## 2 格式

- **ADR-format-01**：正式 ADR 位于 `docs/adr/<4 位数字>-<slug>.md`，首行起为最小 YAML frontmatter，包含必填字段 `id`（4 位数字字符串，与文件名前缀一致）、`title`（非空字符串）、`status`（状态枚举）、`scope`（非空标识字符串数组），可选 `supersedes`（4 位数字 ID 数组）；未知字段报错。
- **ADR-format-02**：正文为自由 Markdown，按“背景与问题 / 决策 / 取舍 / 影响”组织；`docs/adr/_template.md` 是模板，不作为正式 ADR；没有 frontmatter 的自由格式文档不作为正式 ADR 检查。
- **ADR-format-03**：`supersedes` 只能引用已存在的 ADR，禁止自引用；被取代的 ADR 保留原文。

## 3 状态

- **ADR-status-01**：`status` 只能是 `proposed`、`accepted`、`superseded`、`deprecated`；已接受的决策不重写历史，变更时新增 ADR 并在 `supersedes` 中引用旧决策，同时把旧决策标记为 `superseded`。
- **ADR-status-02**：ADR 文件 `id` 在项目内唯一且与文件名前缀一致；同一决策只在一份 ADR 中维护。
