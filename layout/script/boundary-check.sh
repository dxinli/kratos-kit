#!/usr/bin/env bash
# 服务边界检查（ADR-0021 规则①）。
# 为什么不是 depguard：depguard 按 glob 匹配文件、无法区分「本服务」与「兄弟服务」，
# 所以 pkg→app 与 app→tools 两条交给 golangci-lint 的 depguard，
# 跨服务 internal 的引用在这里判定（规则①）。
set -euo pipefail
shopt -s nullglob

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

fail=0
for d in app/service/*/ app/interface/*/; do
  svc="$(basename "$d")"
  # 找该服务下所有 import 了 app/<layer>/<other>/internal 的文件
  hits="$(grep -rhoE '"github\.com/dxinli/layout/app/(service|interface)/[a-z0-9-]+/internal[^"]*"' "$d" --include='*.go' \
          | sed -E 's#.*app/(service|interface)/([a-z0-9-]+)/internal.*#\2#' | sort -u | grep -v "^${svc}$" || true)"
  if [ -n "$hits" ]; then
    echo "boundary: app/*/${svc} 跨服务 import 了 internal：$(echo "$hits" | tr '\n' ' ')" >&2
    fail=1
  fi
done

if [ "$fail" -ne 0 ]; then
  exit 1
fi
echo "boundary-check: OK"
