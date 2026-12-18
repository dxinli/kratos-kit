# 本地依赖层、集成测试与迁移。
# goose 由 sqlc 组件作为 go.mod tool 安装；调用走 go tool，不依赖 PATH 二进制。
GOOSE ?= $(GO) tool goose
COMPOSE_FILE ?= deploy/compose/docker-compose.dev.yml

# 环境文件由 common.mk 的 ENV / ENV_FILE 选择；显式 --env-file，不依赖 Compose 自动加载。
COMPOSE_ENV := $(if $(wildcard $(ENV_FILE)),--env-file $(ENV_FILE),)
COMPOSE := docker compose $(COMPOSE_ENV) -f $(COMPOSE_FILE)

# 领域服务（service / admin）同形态；admin 同样拥有 migrations。
SERVICE_APPS := $(notdir $(patsubst %/,%,$(filter $(ROOT_DIR)/app/service/% $(ROOT_DIR)/app/admin/%,$(APP_DIRS))))
MIGRATING_APPS := $(strip $(foreach a,$(SERVICE_APPS),$(if $(wildcard $(call APP_DIR_FOR,$(a))migrations),$(a))))

DEPLOY_SCRIPT := $(ROOT_DIR)/script/deploy.sh

.PHONY: deploy.env.init deploy.up deploy.down deploy.test.integration deploy.migrate deploy.migrate.% deploy.compose-config

deploy.env.init:
	@ROOT_DIR="$(ROOT_DIR)" bash $(DEPLOY_SCRIPT) env-init

deploy.up:
	@$(COMPOSE) up -d

deploy.down:
	@$(COMPOSE) down -v

deploy.compose-config:
	@$(COMPOSE) config >/dev/null

deploy.test.integration:
	@ROOT_DIR="$(ROOT_DIR)" ENV_FILE="$(ENV_FILE)" COMPOSE="$(COMPOSE)" GO="$(GO)" GOOSE="$(GOOSE)" \
		SERVICE_APPS="$(SERVICE_APPS)" MIGRATING_APPS="$(MIGRATING_APPS)" APP_DIRS="$(strip $(APP_DIRS))" UNITS="$(UNITS)" \
		bash $(DEPLOY_SCRIPT) test-integration

deploy.migrate:
	@ROOT_DIR="$(ROOT_DIR)" ENV_FILE="$(ENV_FILE)" COMPOSE="$(COMPOSE)" GOOSE="$(GOOSE)" \
		MIGRATING_APPS="$(MIGRATING_APPS)" UNITS="$(UNITS)" \
		bash $(DEPLOY_SCRIPT) migrate

deploy.migrate.%:
	@ROOT_DIR="$(ROOT_DIR)" ENV_FILE="$(ENV_FILE)" COMPOSE="$(COMPOSE)" GOOSE="$(GOOSE)" \
		APP="$*" APP_DIR="$(call APP_DIR_FOR,$*)" UNITS="$(UNITS)" \
		bash $(DEPLOY_SCRIPT) migrate "$*"