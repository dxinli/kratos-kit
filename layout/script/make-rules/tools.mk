# 工具链安装与环境
# mise 目录与 protoc-gen-es 拼进 PATH、GOPROXY：只有跑 mise 工具的根上下文需要
MISE ?= $(shell command -v mise 2>/dev/null || { [ -x "$(HOME)/.local/bin/mise" ] && echo "$(HOME)/.local/bin/mise"; })
ifneq ($(MISE),)
export PATH := $(shell $(MISE) env --paths 2>/dev/null | paste -sd: -):$(PATH)
endif
export PATH := $(ROOT_DIR)/clients/packages/types/node_modules/.bin:$(PATH)
export GOPROXY ?= https://goproxy.cn,direct

.PHONY: tools tools.install

tools: tools.install

tools.install:
	@bash $(ROOT_DIR)/script/install-tools.sh
