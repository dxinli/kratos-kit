# 本地依赖层、集成测试与迁移。
# goose 由 sqlc 组件作为 go.mod tool 安装；调用走 go tool，不依赖 PATH 二进制。
GOOSE ?= $(GO) tool goose
COMPOSE_FILE ?= deploy/compose/docker-compose.dev.yml

# 环境文件：ENV=dev（默认）/ci/... 选择 .env.<env>；显式 --env-file，不依赖 Compose 自动加载。
ENV ?= dev
ENV_FILE ?= $(ROOT_DIR)/.env.$(ENV)
COMPOSE_ENV := $(if $(wildcard $(ENV_FILE)),--env-file $(ENV_FILE),)
COMPOSE := docker compose $(COMPOSE_ENV) -f $(COMPOSE_FILE)

# 环境变量优先于 .env 文件：先按文件中的键记录环境/命令行来源的值，再加载文件并恢复。
# .env.<env> 只支持每行 KEY=VALUE（可带 # 注释），由 Make 读入后导出给所有子进程。
ENV_FILE_VARS := $(if $(wildcard $(ENV_FILE)),$(shell sed -n 's/^[[:space:]]*\([A-Za-z_][A-Za-z0-9_]*\)=.*/\1/p' '$(ENV_FILE)' | sort -u))
ENV_FILE_PRESERVE := $(foreach v,$(ENV_FILE_VARS),$(if $(filter environment command,$(origin $(v))),$(v)))
$(foreach v,$(ENV_FILE_PRESERVE),$(eval _ENV_FILE_ORIG_$(v) := $(value $(v))))
-include $(ENV_FILE)
$(foreach v,$(ENV_FILE_PRESERVE),$(eval $(v) := $$(_ENV_FILE_ORIG_$(v))))
ifneq ($(strip $(ENV_FILE_VARS)),)
export $(ENV_FILE_VARS)
endif

.PHONY: deploy.env.init deploy.up deploy.down deploy.test.integration deploy.migrate deploy.migrate.% deploy.compose-config

# 本地环境文件：只在不存在时从模板生成，不覆盖本地修改。
deploy.env.init:
	@bash $(ROOT_DIR)/script/env-init.sh "$(ROOT_DIR)"

deploy.up:
	@$(COMPOSE) up -d

deploy.down:
	@$(COMPOSE) down -v

deploy.compose-config:
	@$(COMPOSE) config >/dev/null

# 集成测试：按需起 postgres、迁移、带 integration tag 跑测试（脚本见 script/test-integration.sh）。
deploy.test.integration:
	@APP="" ROOT_DIR="$(ROOT_DIR)" ENV_FILE="$(ENV_FILE)" COMPOSE="$(COMPOSE)" GO="$(GO)" GOOSE="$(GOOSE)" \
		bash $(ROOT_DIR)/script/test-integration.sh

deploy.migrate:
	@APP="" ROOT_DIR="$(ROOT_DIR)" ENV_FILE="$(ENV_FILE)" COMPOSE="$(COMPOSE)" GO="$(GO)" GOOSE="$(GOOSE)" \
		bash $(ROOT_DIR)/script/migrate.sh

deploy.migrate.%:
	@APP="$*" ROOT_DIR="$(ROOT_DIR)" ENV_FILE="$(ENV_FILE)" COMPOSE="$(COMPOSE)" GO="$(GO)" GOOSE="$(GOOSE)" \
		bash $(ROOT_DIR)/script/migrate.sh