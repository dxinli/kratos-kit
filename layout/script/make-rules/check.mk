# 门禁类命令：服务边界、契约破坏检测与 CI 聚合。
.PHONY: check.boundary check.buf-breaking check.sh check.ci check.ci.gen-drift

check.boundary:
	@bash $(ROOT_DIR)/script/boundary-check.sh

# buf breaking；--exclude-imports：依赖里的选项 proto 不是本仓库契约，换依赖不算破坏。
# 基线：CI 通过 BUF_BREAKING_BASE 传入 PR base 提交或 push 前提交；本地缺省对比 main。
check.buf-breaking:
	@base="$(BUF_BREAKING_BASE)"; \
	if [ -z "$$base" ]; then \
		if git -C "$(ROOT_DIR)" rev-parse --verify -q main >/dev/null 2>&1; then base=main; else base=origin/main; fi; \
	fi; \
	if [ "$$base" = "0000000000000000000000000000000000000000" ]; then \
		echo "===========> buf breaking: base commit is empty, skipped"; \
	elif [ -z "$$(find $(ROOT_DIR)/api $(ROOT_DIR)/app -name '*.proto' -print -quit 2>/dev/null)" ]; then \
		echo "===========> buf breaking: no proto files, skipped"; \
	else \
		echo "===========> buf breaking against $$base"; \
		buf breaking --against ".git#ref=$$base" --exclude-imports; \
	fi

check.sh:
	@echo "===========> shellcheck"
	@shellcheck -x $$(git ls-files '*.sh')

# CI 只调用 make ci；顺序固定：build → vet → lint → shellcheck → test → 生成物漂移 → buf-breaking → compose-config。
check.ci:
	@$(MAKE) go.build.verify
	@$(MAKE) go.vet
	@$(MAKE) go.lint
	@$(MAKE) check.sh
	@$(MAKE) go.test
	@$(MAKE) check.ci.gen-drift
	@$(MAKE) check.buf-breaking
	@$(MAKE) deploy.compose-config

# 生成物漂移检测：重新生成后不允许工作区出现差异。
check.ci.gen-drift:
	@$(MAKE) gen
	@git diff --exit-code
	@test -z "$$(git ls-files --others --exclude-standard)"
