#!/usr/bin/env bash
# 应用导入边界检查（docs/agents/rules/coding.md §1.2）：跨服务 internal 与分层依赖方向，
# 只约束项目内包；pkg→app 与 app→tools 由 golangci-lint depguard 负责。
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

go run ./script/boundarycheck "$root"
