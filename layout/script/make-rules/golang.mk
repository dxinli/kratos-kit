# Go 编译、测试、覆盖率、格式化、静态检查与清理。
.PHONY: go.build.verify go.build go.build.% go.clean go.clean.% go.test go.test.cover go.lint go.fmt go.tidy go.vet go.run.%

# 单元命令与根规则共用同一份命令定义，避免 gofmt/go test/go vet 写两遍。
GOFMT ?= gofmt -s -w
GOTEST ?= $(GO) test -race
GOVET ?= $(GO) vet

# make build APPS="orders users"：构建选择，只影响 go.build 聚合。
APPS ?= $(UNITS)
ifneq ($(filter-out $(UNITS),$(APPS)),)
$(error 未知 app（APPS）: $(filter-out $(UNITS),$(APPS))；可用：$(UNITS))
endif

# 仓库源码（排除 vendor/.git/.tmp/_output），app 部分由单元 fmt 处理。
GO_FILES := $(shell find $(ROOT_DIR) -type f -name '*.go' \
	-not -path '*/vendor/*' -not -path '*/.git/*' \
	-not -path '$(ROOT_DIR)/.tmp/*' -not -path '$(OUTPUT_DIR)/*')
NON_APP_GO_FILES := $(filter-out $(ROOT_DIR)/app/%,$(GO_FILES))
# app 之外的包：根 test/vet 继续覆盖它们；骨架期尚未生成 api/ 时跳过。
REPO_PKGS := $(if $(wildcard $(ROOT_DIR)/api),./api/...) ./pkg/...

# 先全量编译，保证 _output 里没有漏掉某个包。
go.build.verify:
	@$(GO) build ./...

# 单元命令定义为 go.X.%（Makefile.svc include 本文件后直接分发）；聚合规则供根侧与单元共用。

go.build: go.build.verify
	@set -e; for app in $(APPS); do \
		echo "===========> Building $$app"; \
		$(MAKE) go.build.$$app; \
	done

go.build.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(UNITS)）" >&2; exit 1; fi; \
	mkdir -p $(OUTPUT_DIR)/bin; \
	(cd $$d && $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(OUTPUT_DIR)/bin/$* ./cmd)

go.test:
	@set -e; for d in $(APP_DIRS); do \
		echo "===========> Testing $$(basename $$d)"; \
		$(MAKE) go.test.$$(basename $$d); \
	done
	@$(GOTEST) $(REPO_PKGS)

go.test.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(UNITS)）" >&2; exit 1; fi; \
	(cd $$d && $(GOTEST) ./...)

go.test.cover:
	@mkdir -p $(OUTPUT_DIR)
	@$(GO) test -coverprofile=$(OUTPUT_DIR)/coverage.out ./...
	@$(GO) tool cover -func=$(OUTPUT_DIR)/coverage.out | tail -1

go.lint: check.boundary
	@echo "===========> golangci-lint"
	@golangci-lint run ./...

go.fmt:
	@set -e; for d in $(APP_DIRS); do $(MAKE) go.fmt.$$(basename $$d); done
	@$(GOFMT) $(NON_APP_GO_FILES)
	@$(GO) mod edit -fmt

go.fmt.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(UNITS)）" >&2; exit 1; fi; \
	(cd $$d && $(GOFMT) .)

go.tidy:
	@$(GO) mod tidy

go.vet:
	@set -e; for d in $(APP_DIRS); do $(MAKE) go.vet.$$(basename $$d); done
	@$(GOVET) $(REPO_PKGS)

go.vet.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(UNITS)）" >&2; exit 1; fi; \
	(cd $$d && $(GOVET) ./...)

go.run.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(UNITS)）" >&2; exit 1; fi; \
	dsn="$(call APP_DSN,$*)"; \
	if [ -n "$$dsn" ]; then \
		(cd $$d && $(call APP_DSN_VAR,$*)="$$dsn" $(GO) run ./cmd -conf configs/config.yaml); \
	else \
		(cd $$d && $(GO) run ./cmd -conf configs/config.yaml); \
	fi

# app/*/bin 是历史上入库的骨架产物，不能在这里删；构建产物已统一到 _output。
go.clean:
	@echo "===========> Cleaning build output"
	@-rm -rf $(OUTPUT_DIR)

# make clean-orders：只清一个单元的产物（与 go.clean 全量清相对）。
go.clean.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(UNITS)）" >&2; exit 1; fi; \
	rm -f $(OUTPUT_DIR)/bin/$*
