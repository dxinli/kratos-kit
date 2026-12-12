# 按需创建共享 Data 配置消息

`app new` 不再生成空的 `message Data`。应用创建时并不知道是否需要数据后端，空消息只是中间态；共享 `conf.proto` 只保留 `Bootstrap`、`Server`、`conf-imports`、`bootstrap-data` 与 `conf-messages` 标记。首个声明 `Data` 字段的数据组件（postgres / redis）安装时，由 kit 在 `conf-messages` 处创建 `message Data { // kratos-kit:conf-fields }`，在 `bootstrap-data` 处写入 `Data data = 2`，随后写入该组件的字段与 `data:` 配置段；后续数据组件只追加字段。Data 始终留在共享文件里，字段号集中在一处；`Bootstrap` 的 1/2 继续保留给 `server` / `data`，组件字段从 3 起。`Data` 字段不加 `required`：骨架期没有 `data:` 段时该字段为 nil；加 `required` 会让骨架或删掉 `data:` 段的项目启动即校验失败，而不是由组件 data-init 报出可诊断的错误。

**Status**: accepted (2026-12-13). 修订 ADR-0002 与 ADR-0003 中“骨架保留空 Data 消息”的表述。

**Considered Options**:

- 骨架保留空 `message Data`：被否决。应用不知道是否需要数据，空消息是中间态，且会让 `Bootstrap` 引用一个没有配置支撑的类型。
- 把 `Data` 拆到独立的 `conf_data.proto`：被否决。Data 的字段号由多个组件共同占用，拆文件会把字段号所有权分散；`docs/research/q27-component-conf-protos.md` 已记录这一点。
- 由数据组件在自己的 `conf_<component>.proto` 里定义 `Data`：被否决。多个数据组件会重复定义同一消息，且首个组件决定后，后续组件无法安全追加。

**Consequences**:

- 纯骨架应用的 `conf.proto` 没有 Data 类型；数据 schema 在首次安装数据组件时出现。
- 安装引擎必须在同一次运行内先创建共享消息、再插入字段；创建是 kit 的职责，不是组件的模板。
- 已有 Data 消息的项目（旧项目或已安装数据组件的项目）跳过创建步骤，安装保持幂等。
- `app list --check`、安装状态判断与 golden 必须接受“Data 消息可能不存在”的骨架。
