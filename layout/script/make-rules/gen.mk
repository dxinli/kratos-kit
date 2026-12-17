# 只编排各生成器自己的命令；插件配置在 buf.*.yaml，sqlc 配置在各服务 sqlc.yaml。
# 生成顺序固定：proto（api → app 配置 → 客户端）→ sqlc → wire。
.PHONY: gen.run gen.buf gen.buf.client gen.sqlc gen.wire

# 客户端产物只覆盖接入层（app/interface/*）的契约。
CLIENT_APP_DIRS := $(wildcard $(ROOT_DIR)/app/interface/*/)

# wire 无 PATH 二进制（走 go tool），版本钉在 go.mod 的 tool 指令（docs/agents/rules/engineering.md §2）。
WIRE ?= $(GO) tool wire

# sqlc 由 sqlc 组件作为 go.mod tool 安装；调用走 go tool，不依赖 PATH 二进制。
SQLC := $(GO) tool sqlc

# 顺序执行：wire 要读刚生成的 pb.go，不能与 buf 并行。
gen.run:
	@$(MAKE) gen.buf
	@$(MAKE) gen.sqlc
	@$(MAKE) gen.wire

# 三份模板按职责分工：api → Go/gRPC/HTTP，app → 启动配置 conf.pb.go，
# app/interface/* → TS/OpenAPI（buf.gen.client.yaml）。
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
	@$(MAKE) gen.buf.client

# 按 interface 应用拼 --path，避免把服务层契约暴露给前端。
gen.buf.client:
	@set -e; paths=""; \
	for d in $(CLIENT_APP_DIRS); do \
		name=$$(basename $$d); \
		paths="$$paths --path api/$$name/v1"; \
	done; \
	if [ -n "$$paths" ]; then \
		echo "===========> buf generate (client)"; \
		buf generate --template buf.gen.client.yaml $$paths; \
	else \
		echo "===========> buf generate (client): no interface apps, skipped"; \
	fi

gen.sqlc:
	@set -e; for d in $(APP_DIRS); do \
		d=$${d%/}; \
		if [ -f $$d/sqlc.yaml ]; then \
			echo "===========> sqlc generate $$d"; \
			(cd $$d && $(SQLC) generate); \
		fi; \
	done

# wire 的注入图有两代布局：试点单元在 cmd/wire.go，其余在 internal/wire/wire.go。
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
