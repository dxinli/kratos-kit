#!/usr/bin/env bash
# 工具链安装的唯一入口（make setup 转发）；版本纪律见 docs/agents/rules/tools.md。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

# mise 官方安装脚本落在 ~/.local/bin，当前 shell 未必已经加载。
export PATH="$HOME/.local/bin:$PATH"

if ! command -v mise >/dev/null 2>&1; then
  echo "安装 mise（https://mise.run）..."
  curl -fsSL https://mise.run | sh
fi

go mod download
mise install
pnpm --dir clients/packages/types install --frozen-lockfile

# 本地环境文件：只在不存在时从模板生成，不覆盖本地修改。
if [ ! -f .env.dev ]; then
  cp .env.dev.example .env.dev
  echo "已生成 .env.dev（来自 .env.dev.example）"
fi
