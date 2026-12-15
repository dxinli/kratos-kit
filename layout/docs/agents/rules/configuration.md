# 配置约束

- **启动配置**只由 Kratos `config` 从 `configs/config.yaml` + 环境变量读一次；结构由 `internal/conf/conf.proto` 经 `buf.gen.config.yaml` 生成 `conf.pb.go`，手写 `validate.go`（`Validate()` 调 protovalidate）与 `helpers.go`（时长等字段解析）。
- proto 只描述结构，默认值留在 YAML；密钥、DSN、下游地址走环境变量（前缀 `LAYOUT_`），用 `${KEY:default}` 占位符落入嵌套字段。
- 业务配置不在本脚手架范围；使用方自行定义来源、版本、下发与回滚策略，并保持单一事实源。
