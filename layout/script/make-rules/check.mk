# 门禁类命令：不生成任何东西，只做校验——服务边界与契约破坏检测。
.PHONY: check.boundary check.buf-breaking

check.boundary:
	@bash $(ROOT_DIR)/script/boundary-check.sh

# buf breaking against main；--exclude-imports：依赖里的选项 proto 不是本仓库契约，换依赖不算破坏。
check.buf-breaking:
	@echo "===========> buf breaking against main"
	@buf breaking --against '.git#branch=main' --exclude-imports

check.sh:
	@echo "===========> shellcheck"
	@shellcheck -x $$(git ls-files '*.sh')
