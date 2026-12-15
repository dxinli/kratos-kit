# 本地依赖层、集成测试与迁移。
# goose 由 sqlc 组件作为 go.mod tool 安装；调用走 go tool，不依赖 PATH 二进制。
GOOSE ?= $(GO) tool goose
COMPOSE_FILE ?= deploy/compose/docker-compose.dev.yml
COMPOSE := docker compose -f $(COMPOSE_FILE)

.PHONY: deploy.up deploy.down deploy.test-it deploy.migrate deploy.migrate.% deploy.compose-config

deploy.up:
	@$(COMPOSE) up -d

deploy.down:
	@$(COMPOSE) down -v

deploy.compose-config:
	@$(COMPOSE) config >/dev/null

# DB：外部 DSN（CI 的 GitHub services 直连）；未设置则走 compose，DSN 由 LAYOUT_TEST_DATABASE_SOURCE 提供。
DB ?=
DSN ?= $(or $(DB),$(LAYOUT_TEST_DATABASE_SOURCE))

deploy.test-it:
	@if [ -z "$(DB)" ]; then $(COMPOSE) up -d --wait postgres; fi # 未传 `DB` 时 `make test-it` 起 compose，本机联调用。
	@set -e; for d in $(APP_DIRS); do \
		if [ -d $$d/migrations ]; then \
			app=$$(basename $$d); \
			LAYOUT_DATA_DATABASE_SOURCE="$(DSN)" $(MAKE) deploy.migrate.$$app; \
		fi; \
	done
	@$(GO) test -tags=integration ./app/... -count=1

deploy.migrate:
	@set -e; for d in $(APP_DIRS); do \
		if [ -d $$d/migrations ]; then \
			app=$$(basename $$d); \
			$(MAKE) deploy.migrate.$$app; \
		fi; \
	done

# 迁移需要真实 DSN；缺失时给出可执行的下一步，而不是让 goose 报难懂的错。
# 供根 Makefile 的 migrate-<svc> 调用；只迁移一个单元。
deploy.migrate.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(UNITS)）" >&2; exit 1; fi; \
	test -d $$d/migrations || { echo "$* 没有 migrations 目录" >&2; exit 1; }; \
	test -n "$$LAYOUT_DATA_DATABASE_SOURCE" || { echo "未设置 LAYOUT_DATA_DATABASE_SOURCE" >&2; exit 1; }; \
	cd $$d && $(GOOSE) -dir migrations postgres "$$LAYOUT_DATA_DATABASE_SOURCE" up
