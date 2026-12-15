# 配置约束

- **启动配置**只由 Kratos `config` 从 `configs/config.yaml` + 环境变量读一次；结构由 `internal/conf/conf.proto` 经 `buf.gen.config.yaml` 生成 `conf.pb.go`，手写 `validate.go`（`Validate()` 调 protovalidate）与 `helpers.go`（时长等字段解析）。
- proto 只描述结构，默认值留在 YAML；密钥、DSN、下游地址走环境变量（前缀为 app 名大写下划线，如 `FULFILLMENT_`），用 `${KEY:default}` 占位符落入嵌套字段。
- 本地环境变量来自项目根 `.env.<env>`（`ENV ?= dev` 选择；`make setup` 从 `.env.dev.example` 生成 `.env.dev`，不覆盖已有文件）；Make 的 `run` / `migrate` / `test-it` 按 app 名派生 `<APP>_DATABASE_DSN` 并注入子进程，应用代码不读取 `.env`。
- 业务配置不在本脚手架范围；使用方自行定义来源、版本、下发与回滚策略，并保持单一事实源。
