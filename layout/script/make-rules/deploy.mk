# 本地依赖层、集成测试与迁移；具体服务、环境变量与钩子由已安装组件提供。
COMPOSE_FILE ?= deploy/compose/docker-compose.dev.yml

# 组件把本地服务片段与默认环境变量写到 deploy/compose/dev/；Make 只做通用合并。
COMPOSE_DEV_DIR := $(ROOT_DIR)/deploy/compose/dev
COMPOSE_FRAGMENTS := $(sort $(wildcard $(COMPOSE_DEV_DIR)/*.yml))
COMPOSE_DEV_ENV := $(sort $(wildcard $(COMPOSE_DEV_DIR)/*.env))

# 环境文件由 common.mk 的 ENV / ENV_FILE 选择；组件默认值在前，项目文件覆盖在后，显式 --env-file。
COMPOSE_ENV := $(foreach f,$(COMPOSE_DEV_ENV),--env-file $(f)) $(if $(wildcard $(ENV_FILE)),--env-file $(ENV_FILE),)
COMPOSE_FLAGS := -f $(COMPOSE_FILE) $(foreach f,$(COMPOSE_FRAGMENTS),-f $(f))
COMPOSE := docker compose $(COMPOSE_ENV) $(COMPOSE_FLAGS)

# 领域服务（service / admin）同形态；admin 同样拥有 migrations。
SERVICE_APPS := $(notdir $(patsubst %/,%,$(filter $(ROOT_DIR)/app/service/% $(ROOT_DIR)/app/admin/%,$(APP_DIRS))))
MIGRATING_APPS := $(strip $(foreach a,$(SERVICE_APPS),$(if $(wildcard $(call APP_DIR_FOR,$(a))migrations),$(a))))

DEPLOY_SCRIPT := $(ROOT_DIR)/script/deploy.sh

.PHONY: deploy.env.init deploy.up deploy.down deploy.test.integration deploy.migrate deploy.migrate.% deploy.compose-config

deploy.env.init:
	@ROOT_DIR="$(ROOT_DIR)" bash $(DEPLOY_SCRIPT) env-init

deploy.up:
	@if [ -z "$(strip $(COMPOSE_FRAGMENTS))" ]; then echo "===========> up: no component dev services"; else $(COMPOSE) up -d; fi

deploy.down:
	@if [ -z "$(strip $(COMPOSE_FRAGMENTS))" ]; then echo "===========> down: no component dev services"; else $(COMPOSE) down -v; fi

deploy.compose-config:
	@if [ -z "$(strip $(COMPOSE_FRAGMENTS))" ]; then echo "===========> compose-config: no component dev services"; else $(COMPOSE) config >/dev/null; fi

deploy.test.integration:
	@ROOT_DIR="$(ROOT_DIR)" ENV_FILE="$(ENV_FILE)" COMPOSE="$(COMPOSE)" GO="$(GO)" \
		SERVICE_APPS="$(SERVICE_APPS)" MIGRATING_APPS="$(MIGRATING_APPS)" APP_DIRS="$(strip $(APP_DIRS))" UNITS="$(UNITS)" \
		bash $(DEPLOY_SCRIPT) test-integration

deploy.migrate:
	@ROOT_DIR="$(ROOT_DIR)" ENV_FILE="$(ENV_FILE)" COMPOSE="$(COMPOSE)" GO="$(GO)" \
		MIGRATING_APPS="$(MIGRATING_APPS)" UNITS="$(UNITS)" \
		bash $(DEPLOY_SCRIPT) migrate

deploy.migrate.%:
	@ROOT_DIR="$(ROOT_DIR)" ENV_FILE="$(ENV_FILE)" COMPOSE="$(COMPOSE)" GO="$(GO)" \
		APP="$*" APP_DIR="$(call APP_DIR_FOR,$*)" UNITS="$(UNITS)" \
		bash $(DEPLOY_SCRIPT) migrate "$*"