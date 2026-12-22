---
paths:
  - "internal/docs/**"
  - "internal/rulepack/**"
  - "internal/preset/**"
  - "internal/blueprint/**"
  - "internal/skill/**"
  - "internal/adr/**"
  - "internal/command/preset/**"
  - "internal/command/blueprint/**"
  - "internal/command/docs/**"
  - "internal/command/skills/**"
  - "internal/command/project/new/docsstep.go"
  - "internal/command/project/new/orchestrate.go"
  - "layout/docs/**"
  - "layout/AGENTS.md"
  - "layout/GLOSSARY.md"
  - "layout/README.md"
---

# docs / preset / blueprint / 规则包 / skill 域规则

实现规格：`docs/spec/docs-render.md`、`preset.md`、`blueprint.md`、`rule-packs.md`、`skill-agent.md`；文件归属见 `docs/spec/conventions.md`；决策见 `docs/adr/0011-layout-preset-blueprint-ownership.md` 与 `0012-rules-index-separation.md`；术语查 `GLOSSARY.md`（preset、blueprint、核心规则、能力规则包、激活规则包、消费者文档）；迁移说明见 `docs/migration.md`。

- 所有权三分：layout 只放项目骨架与核心文档/核心规则；preset、能力规则包、组件目录与模板在 kit 侧内嵌资源，不复制进 layout 或消费者项目；受管消费者文档创建后归消费者所有。
- blueprint 是消费者拥有的输入：kit 只读、校验、计划，不生成、不修改、不复制、不删除；没有 blueprint 时逐条命令流程仍有效，缺失信息渲染为固定 `TODO` 措辞，不编造。
- 发布给消费者项目的完成态文档不得包含 preset 源文件/路径/具体名称、规则包源/模板、组件模板、`kratos-kit:` 槽位标记、条件规则原文、未激活规则包或模板/kit 分工叙述；所有受管渲染输出首行带固定所有权头，内容确定（无时间戳/版本/随机值，LF、末尾换行）。
- 文档只由 `project new` 初始创建与显式 `docs render` 写入；`app new`、`app component add`、`gen *` 不写、不渲染、不检查 `docs/`；消费者自有文档与 ADR 正文不读取、不校验、不覆盖。`docs render` 默认 `skip-existing`，仅 `--force` 覆盖受管输出并清理带所有权头的已知 stale 规则包；`app new` / `app component add` / `gen *` 后只有显式 `docs render` 才刷新规则与文档。
- 核心规则（`coding.md`/`engineering.md`/`adr.md`）始终渲染；能力规则包按“元数据已安装组件 + 应用层 + preset `extra_packs`”激活并规范排序；`AGENTS.md` 纯静态，只路由核心规则并指向规则索引 `docs/agents/rules/README.md`，不出现包名或插入标记；规则索引只列当前激活包及任务→包路由表，不出现未激活包名。组件目录 `rule_packs` 是映射权威；preset 不重复实现 DAG 解析。
- preset 校验 schema/名称/未知字段/路径逃逸/`extends` 继承/策略键类型/文档模板白名单；源在 kit 侧或外部本地路径/git URL，临时克隆清理；查询只读。规则包正文只允许 `{{policy:"<key>"}}` 占位符，缺失策略在写盘前失败。
- 元数据保持 `schema = 1`，preset 来源仅在成功写入时记录；旧项目/旧元数据/外部 `--layout` 行为不变，不强制迁移。
- `docs check --adr` 显式、只读、opt-in，只检查正式命名且带 frontmatter 的 ADR，自由格式文档与 `_template.md` 跳过；`app list --check` 范围保持结构/组件，不检查文档。
- skill 资产内嵌在 `internal/skill/assets/`（不进入 `layout/`），按清单拥有并原子安装，只更新清单内文件；CLI 非交互、JSON + 稳定错误码；skill 不直接写元数据、结构或受管文档。
- 验证：根命令接缝行为测试、golden/absence 断言（含无泄漏、所有权头、AGENTS 静态核心路由、规则索引、GLOSSARY）、兼容性测试与文档一致性测试；提交前跑 `go test -race ./...` 与仓库诊断。
