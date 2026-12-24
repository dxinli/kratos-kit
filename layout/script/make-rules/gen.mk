# 只编排通用生成阶段：buf（Go/配置）→ 组件生成钩子 → wire。
.PHONY: gen.run gen.buf gen.components gen.wire

# wire 无 PATH 二进制（走 go tool），版本钉在 go.mod 的 tool 指令（docs/agents/rules/engineering.md §2）。
WIRE ?= $(GO) tool wire

# 顺序执行：wire 要读刚生成的 pb.go，不能与 buf 并行。
gen.run:
	@$(MAKE) gen.buf
	@$(MAKE) gen.components
	@$(MAKE) gen.wire

# 核心代码生成模板：api → Go/gRPC/HTTP，app → 启动配置 conf.pb.go。
gen.buf:
	@if [ -d "$(ROOT_DIR)/api" ] && [ -n "$$(find $(ROOT_DIR)/api -name '*.proto' -print -quit 2>/dev/null)" ]; then \
		echo "===========> buf generate (api)"; \
		buf generate; \
	else \
		echo "===========> buf generate (api): no proto files, skipped"; \
	fi
	@if [ -d "$(ROOT_DIR)/app" ] && [ -n "$$(find $(ROOT_DIR)/app -name '*.proto' -print -quit 2>/dev/null)" ]; then \
		echo "===========> buf generate (app conf)"; \
		buf generate --template buf.gen.config.yaml; \
	else \
		echo "===========> buf generate (app conf): no proto files, skipped"; \
	fi

# 组件生成钩子：已安装组件在 script/gen.d/*.sh 中声明自己的生成命令。
gen.components:
	@set -e; for f in $(ROOT_DIR)/script/gen.d/*.sh; do \
		[ -f "$$f" ] || continue; \
		echo "===========> component gen $$(basename "$$f" .sh)"; \
		ROOT_DIR="$(ROOT_DIR)" GO="$(GO)" bash "$$f" "$(ROOT_DIR)"; \
	done

# wire 在应用内查找 wire.go：兼容 cmd/wire.go 与 internal/wire/wire.go 两种布局。
gen.wire:
	@set -e; for d in $(APP_DIRS); do \
		d=$${d%/}; \
		if [ -f $$d/cmd/wire.go ]; then \
			echo "===========> wire $$d/cmd"; \
			(cd $$d && $(WIRE) ./cmd); \
		elif [ -f $$d/internal/wire/wire.go ]; then \
			echo "===========> wire $$d/internal/wire"; \
			(cd $$d && $(WIRE) ./internal/wire); \
		fi; \
	done
