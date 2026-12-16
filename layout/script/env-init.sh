#!/usr/bin/env bash
# 本地环境文件初始化：只在 .env.dev 不存在时从 .env.example 复制，不覆盖本地修改。
set -euo pipefail

root="${1:?root dir required}"

if [ ! -f "$root/.env.dev" ] && [ -f "$root/.env.example" ]; then
  cp "$root/.env.example" "$root/.env.dev"
  echo "已生成 .env.dev（来自 .env.example）"
fi