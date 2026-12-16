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

.PHONY: deploy.env.init deploy.up deploy.down deploy.test-it deploy.migrate deploy.migrate.% deploy.compose-config

# 本地环境文件：只在不存在时从模板生成，不覆盖本地修改。
deploy.env.init:
	@if [ ! -f "$(ROOT_DIR)/.env.dev" ] && [ -f "$(ROOT_DIR)/.env.example" ]; then \
		cp "$(ROOT_DIR)/.env.example" "$(ROOT_DIR)/.env.dev"; \
		echo "已生成 .env.dev（来自 .env.example）"; \
	fi

deploy.up:
	@$(COMPOSE) up -d

deploy.down:
	@$(COMPOSE) down -v

deploy.compose-config:
	@$(COMPOSE) config >/dev/null

# 库名约定：<project>_<app>；project 取 go.mod module 末段（跳过 /vN），非字母数字转下划线。
PROJECT_NAME ?= $(shell sed -n 's/^module //p' $(ROOT_DIR)/go.mod | head -n1 | awk -F/ '{n=NF; if (n>1 && $$n ~ /^v[0-9]+$$/) n--; print $$n}' | tr '[:upper:]' '[:lower:]' | sed 's/[^a-z0-9]/_/g')
sanitize_db = $(shell printf '%s' '$1' | tr '[:upper:]' '[:lower:]' | sed 's/[^a-z0-9]/_/g')
app_prefix = $(shell printf '%s' '$1' | tr '[:lower:]' '[:upper:]' | sed 's/[^A-Z0-9]/_/g; s/_*$$//')

DB_NAME_FOR = $(PROJECT_NAME)_$(call sanitize_db,$1)
APP_DSN_VAR = $(call app_prefix,$1)_DATABASE_DSN

# 每个 service app 的 DSN：优先环境变量/命令行的 <APP>_DATABASE_DSN，否则由 POSTGRES_* 派生。
APP_DSN = $(if $(filter $(ROOT_DIR)/app/service/$1/,$(APP_DIRS)),$(if $(value $(call APP_DSN_VAR,$1)),$(value $(call APP_DSN_VAR,$1)),$(if $(and $(POSTGRES_USER),$(POSTGRES_HOST_PORT)),postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@127.0.0.1:$(POSTGRES_HOST_PORT)/$(call DB_NAME_FOR,$1)?sslmode=disable,)),)

SERVICE_APPS := $(notdir $(patsubst %/,%,$(wildcard $(ROOT_DIR)/app/service/*/)))
MIGRATING_APPS := $(foreach a,$(SERVICE_APPS),$(if $(wildcard $(ROOT_DIR)/app/service/$(a)/migrations),$(a)))
# 没有外部 DSN、需要本地 compose 建库的 app。
LOCAL_APPS := $(foreach a,$(MIGRATING_APPS),$(if $(value $(call APP_DSN_VAR,$a)),,$(a)))

deploy.test-it:
	@if [ -n "$(LOCAL_APPS)" ]; then $(COMPOSE) up -d --wait postgres; fi # 全部 app 都有外部 DSN 时不起 compose。
	@set -e; for app in $(MIGRATING_APPS); do $(MAKE) deploy.migrate.$$app; done
	@if [ -n "$(strip $(APP_DIRS))" ]; then \
		set -e; $(foreach a,$(SERVICE_APPS),$(if $(call APP_DSN,$a),$(call APP_DSN_VAR,$a)='$(call APP_DSN,$a)' )) $(GO) test -tags=integration ./app/... -count=1; \
	else \
		echo "===========> Integration tests: no apps, skipped"; \
	fi

deploy.migrate:
	@set -e; for app in $(MIGRATING_APPS); do $(MAKE) deploy.migrate.$$app; done

# 迁移需要真实 DSN；缺失时给出可执行的下一步，而不是让 goose 报难懂的错。
# 使用派生 DSN 时按需创建库；外部 DSN（环境变量或命令行提供）假定库已就绪。
deploy.migrate.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(UNITS)）" >&2; exit 1; fi; \
	test -d $$d/migrations || { echo "$* 没有 migrations 目录" >&2; exit 1; }; \
	dsn="$(call APP_DSN,$*)"; \
	if [ -z "$$dsn" ]; then echo "未找到 $* 的 DSN：请设置 $(call APP_DSN_VAR,$*)（外部库）或运行 make setup 生成 $(ENV_FILE)" >&2; exit 1; fi; \
	if [ -z "$(value $(call APP_DSN_VAR,$*))" ]; then \
		db="$(call DB_NAME_FOR,$*)"; \
		$(COMPOSE) exec -T postgres psql -v ON_ERROR_STOP=1 -U "$(or $(POSTGRES_USER),app)" -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='$$db'" | grep -q 1 || \
		$(COMPOSE) exec -T postgres psql -v ON_ERROR_STOP=1 -U "$(or $(POSTGRES_USER),app)" -d postgres -c "CREATE DATABASE \"$$db\""; \
	fi; \
	cd $$d && $(GOOSE) -dir migrations postgres "$$dsn" up
