#!/usr/bin/env bash
# 启动单个应用：检查应用目录，按 app 名派生并注入 DSN。
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib.sh
source "$script_dir/lib.sh"

root="${ROOT_DIR:?ROOT_DIR is required}"
app="${APP:?APP is required}"
go="${GO:-go}"
read -r -a go_cmd <<< "$go"

dir="$(app_dir_for "$root" "$app")"
if [ -z "$dir" ]; then
  echo "未知 app: $app（可用：$(unit_names "$root" | tr '\n' ' ')）" >&2
  exit 1
fi

dsn="$(app_dsn "$root" "$app")"
cd "$dir"
if [ -n "$dsn" ]; then
  var="$(app_dsn_var "$app")"
  exec env "$var=$dsn" "${go_cmd[@]}" run ./cmd -conf configs/config.yaml
fi
exec "${go_cmd[@]}" run ./cmd -conf configs/config.yaml