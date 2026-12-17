# 工具链安装与环境
# 前置约定：Go、mise、Node、pnpm 由用户安装并在 PATH 中，本仓库不自动安装。
# mise 目录与 protoc-gen-es 拼进 PATH、GOPROXY：只有跑 mise 工具的根上下文需要。
MISE ?= mise
export PATH := $(shell $(MISE) env --paths 2>/dev/null | paste -sd: -):$(PATH)
export PATH := $(ROOT_DIR)/clients/packages/types/node_modules/.bin:$(PATH)
export GOPROXY ?= https://goproxy.cn,direct

.PHONY: tools tools.install tools.install.go tools.install.mise tools.install.pnpm

tools: tools.install

tools.install:
	@$(MAKE) tools.install.go
	@$(MAKE) tools.install.mise
	@$(MAKE) tools.install.pnpm

tools.install.go:
	@$(GO) mod download

tools.install.mise:
	@command -v $(MISE) >/dev/null 2>&1 || { echo "缺少 mise：请先安装（https://mise.run）并确保在 PATH 中" >&2; exit 1; }
	@$(MISE) install

tools.install.pnpm:
	@pnpm --dir $(ROOT_DIR)/clients/packages/types install --frozen-lockfile