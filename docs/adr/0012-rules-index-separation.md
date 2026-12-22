# 规则索引与 AGENTS.md 静态核心路由

## 背景

ADR-0011 把 layout 的 `AGENTS.md` 定为带规则包插入点的核心路由源：`project new` 与 `docs render` 在 `AGENTS.md` 中替换两个 `kratos-kit` 标记，把激活的能力规则包路径与任务路由填进核心路由列表和核心路由表。

这种写法让 layout 模板源看起来像带机器槽位的半成品，同时同一份激活包信息在 `AGENTS.md` 中重复出现两次（约束列表与任务路由表）。消费者项目最终输出不含标记，但模板源的可读性与维护成本不理想。

## 决策

把能力规则包的索引与任务路由从 `AGENTS.md` 拆到独立生成的规则索引：

1. `layout/AGENTS.md` 与内置模板保持纯静态：只列出三个核心规则路径，给出一行静态说明指向 `docs/agents/rules/README.md`，并保留核心规则的任务路由表；不出现任何规则包名、包路径或插入标记。
2. `docs/agents/rules/README.md` 作为受管渲染输出，始终由 kit 内部模板生成（不来自 layout 源）：声明核心规则始终生效并链接 `AGENTS.md`，只索引当前激活的能力规则包（任务、包名、包文件相对链接），按规范顺序输出；无激活包时输出固定空态文案。
3. 规则包激活条件与规范顺序保持不变；规则索引只存在当前激活包信息，不出现未激活包名、preset 来源、模板槽位或规则正文。
4. `docs render` 对 `AGENTS.md` 直接使用静态源；layout 源缺失、仍含旧插入标记或缺少规则索引指针时回退内置静态模板。`docs/agents/rules/README.md` 遵循与其它受管输出相同的所有权头、`skip-existing`、`--force` 与原子写语义。
5. `AGENTS.md` 的核心规则路由与规则索引的能力包路由各自单一来源，不互相复制。

## 取舍

- **保留 `AGENTS.md` 插入标记**：只需改模板替换逻辑，但模板源被机器标记污染，且任务路由与约束列表重复表达同一激活集合；被否决。
- **完全由 `AGENTS.md` 单文件承担动态路由**：少一跳，但无法同时保持根入口静态可读；被否决。
- **把规则索引放进 `layout/` 源并保留标记**：只是把标记从 `AGENTS.md` 移到另一个 layout 文件，仍污染 layout 源；改为由 kit 内部模板生成。
- **规则索引复制核心规则路由**：会与 `AGENTS.md` 双重维护，违背单一事实源；规则索引只链接 `AGENTS.md`。

## 影响

- 受管输出新增 `docs/agents/rules/README.md`；`docs/agents/rules/` 下为三个核心文件、规则索引与 `packs/<active>.md`。
- `AGENTS.md` 不再出现能力规则包名与插入标记；golden、absence、路由一致性与预算测试改为断言静态核心路由与规则索引。
- 旧项目与外部旧 layout 兼容：已有文档默认 `skip-existing` 保留，显式 `docs render --force` 刷新；含旧标记的 layout 源回退内置静态模板。
- 修订 ADR-0011 中 `AGENTS.md` 带规则包插入点的细节，其余 layout/preset/blueprint/文档所有权决策不变。

**Status**: accepted (2026-12-23)。关联 ADR-0011。