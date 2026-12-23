# 全仓唯一构建入口：常用目标留在这里，分类实现放 script/make-rules/*.mk。

# 默认动作先规划再执行：tidy → gen → format → lint → test → build。
.DEFAULT_GOAL := all

include script/make-rules/common.mk
include script/make-rules/tools.mk
include script/make-rules/golang.mk
include script/make-rules/gen.mk
include script/make-rules/deploy.mk
include script/make-rules/check.mk

define USAGE_OPTIONS

Options:
  V                Set to 1 to keep `make -C` directory chatter. Default is 0.
  APPS             Apps to build. Default is all discovered under app/{service,admin,interface}.
                   Example: make build APPS="orders users"
  COMPOSE_FILE     Compose file used by up/down/test-integration.
                   Default is deploy/compose/docker-compose.dev.yml.
endef
export USAGE_OPTIONS

## all: tidy + gen + format + lint + test + build.
.PHONY: all
all: tidy gen format lint test build

## setup: Install Go modules, mise tools and component setup hooks, and initialize local .env.dev; Go/mise must be on PATH.
.PHONY: setup
setup:
	@$(MAKE) tools.install
	@$(MAKE) deploy.env.init

## tidy: go mod tidy.
.PHONY: tidy
tidy:
	@$(MAKE) go.tidy

## format: gofmt -s -w over all Go files + go mod edit -fmt.
.PHONY: format
format:
	@$(MAKE) go.fmt

## gen: Generate everything (proto → component generators → wire).
.PHONY: gen
gen:
	@$(MAKE) gen.run

## build: Build every app into _output/bin (see APPS option).
.PHONY: build
build:
	@$(MAKE) go.build

## vet: Static analysis (per unit + repo packages).
.PHONY: vet
vet:
	@$(MAKE) go.vet

## test: Unit tests with -race.
.PHONY: test
test:
	@$(MAKE) go.test

## cover: Unit tests with coverage in _output/coverage.out.
.PHONY: cover
cover:
	@$(MAKE) go.test.cover

## test-integration: Integration tests against active component dependencies (compose + migrations).
.PHONY: test-integration
test-integration:
	@$(MAKE) deploy.test.integration

## lint: golangci-lint + cross-service check boundary + shellcheck
.PHONY: lint
lint:
	@$(MAKE) go.lint
	@$(MAKE) check.sh

## boundary-check: Enforce app layer and cross-service import boundaries.
.PHONY: boundary-check
boundary-check:
	@$(MAKE) check.boundary

## buf-breaking: Contract breaking check against main.
.PHONY: buf-breaking
buf-breaking:
	@$(MAKE) check.buf-breaking

## ci: Run all CI gates (build → vet → lint → shellcheck → test → gen drift → buf-breaking → compose-config).
.PHONY: ci
ci:
	@$(MAKE) check.ci

## migrate: Run component-provided migrations for applicable apps.
.PHONY: migrate
migrate:
	@$(MAKE) deploy.migrate

## up: Start local dependencies contributed by installed components.
.PHONY: up
up:
	@$(MAKE) deploy.up

## down: Stop local dependencies and drop their volumes.
.PHONY: down
down:
	@$(MAKE) deploy.down

## compose-config: Validate the dev compose file.
.PHONY: compose-config
compose-config:
	@$(MAKE) deploy.compose-config

## clean: Remove _output.
.PHONY: clean
clean:
	@$(MAKE) go.clean

## help: Show this help.
.PHONY: help
help: Makefile
	@printf "\nUsage: make <TARGETS> <OPTIONS> ...\n\nTargets:\n"
	@sed -n 's/^##//p' $< | column -t -s ':' | sed -e 's/^/ /'
	@echo "$$USAGE_OPTIONS"
