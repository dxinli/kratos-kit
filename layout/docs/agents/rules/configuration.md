# 配置约束

- **启动配置**只由 Kratos `config` 从 `configs/config.yaml` + 环境变量读一次；结构由 `internal/conf/conf.proto` 经 `buf.gen.config.yaml` 生成 `conf.pb.go`，手写 `validate.go`（`Validate()` 调 protovalidate）与 `helpers.go`（时长等字段解析）。
- proto 只描述结构，默认值留在 YAML；密钥、DSN、下游地址走环境变量（前缀为 app 名大写下划线，如 `ORDERS_`），用 `${KEY:default}` 占位符落入嵌套字段。
- 本地环境变量来自项目根 `.env.<env>`（`ENV ?= dev` 选择，每行 `KEY=VALUE`，`#` 开头的行是注释；`make setup` 由 `deploy.env.init` 从 `.env.example` 生成 `.env.dev`，不覆盖已有文件）。`script/deploy.sh` 在 `run` / `migrate` / `test-integration` 前加载并导出其中全部变量，shell/命令行设置的环境变量优先；组件变量（如 `<APP>_AUTH_SECRET`、`<APP>_DATA_REDIS_ADDR`）在脚本目录下都能读到。`<APP>_DATABASE_DSN` 未显式提供时按 app 名派生。应用代码不读取 `.env`。
- 生产环境不提交 `.env` 文件：真实环境变量由部署环境或密钥管理注入；需要提供的键按 app 前缀命名，例如 `<APP>_DATABASE_DSN`、`<APP>_AUTH_SECRET`。CI 固定使用入库的 `.env.ci`（`ENV=ci`）。
- 业务配置不在本脚手架范围；使用方自行定义来源、版本、下发与回滚策略，并保持单一事实源。
