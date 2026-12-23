# 工具链安装与环境
# 前置约定：Go、mise 与组件 setup 钩子所需的前置工具由用户安装并在 PATH 中。
# mise 目录拼进 PATH、GOPROXY：只有跑 mise 工具的根上下文需要。
MISE ?= mise
export PATH := $(shell $(MISE) env --paths 2>/dev/null | paste -sd: -):$(PATH)
export GOPROXY ?= https://goproxy.cn,direct

.PHONY: tools tools.install tools.install.go tools.install.mise tools.install.components

tools: tools.install

tools.install:
	@$(MAKE) tools.install.go
	@$(MAKE) tools.install.mise
	@$(MAKE) tools.install.components

tools.install.go:
	@$(GO) mod download

tools.install.mise:
	@command -v $(MISE) >/dev/null 2>&1 || { echo "缺少 mise：请先安装（https://mise.run）并确保在 PATH 中" >&2; exit 1; }
	@$(MISE) install

tools.install.components:
	@set -e; for f in $(ROOT_DIR)/script/setup.d/*.sh; do \
		[ -f "$$f" ] || continue; \
		echo "===========> component setup $$(basename "$$f" .sh)"; \
		ROOT_DIR="$(ROOT_DIR)" bash "$$f" "$(ROOT_DIR)"; \
	done
