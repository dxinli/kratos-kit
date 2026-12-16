#!/usr/bin/env bash
# goose 迁移：APP 为空时迁移所有带 migrations 的 service app。
# 派生 DSN 时按需创建库；外部 DSN（环境变量/命令行/.env 提供）假定库已就绪。
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib.sh
source "$script_dir/lib.sh"

root="${ROOT_DIR:?ROOT_DIR is required}"
env_file="${ENV_FILE:-}"
read -r -a compose_cmd <<< "${COMPOSE:?COMPOSE is required}"
read -r -a goose_cmd <<< "${GOOSE:-go tool goose}"

migrate_one() {
  local app="$1" dir dsn var db
  dir="$(app_dir_for "$root" "$app")"
  if [ -z "$dir" ]; then
    echo "未知 app: $app（可用：$(unit_names "$root" | tr '\n' ' ')）" >&2
    exit 1
  fi
  if [ ! -d "$dir/migrations" ]; then
    echo "$app 没有 migrations 目录" >&2
    exit 1
  fi
  dsn="$(app_dsn "$root" "$app")"
  var="$(app_dsn_var "$app")"
  if [ -z "$dsn" ]; then
    echo "未找到 $app 的 DSN：请设置 $var（外部库）或运行 make setup 生成 $env_file" >&2
    exit 1
  fi
  if [ -z "${!var:-}" ]; then
    db="$(db_name_for "$root" "$app")"
    "${compose_cmd[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -U "${POSTGRES_USER:-app}" -d postgres -tAc \
      "SELECT 1 FROM pg_database WHERE datname='$db'" | grep -q 1 ||
      "${compose_cmd[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -U "${POSTGRES_USER:-app}" -d postgres -c \
        "CREATE DATABASE \"$db\""
  fi
  (
    cd "$dir"
    exec "${goose_cmd[@]}" -dir migrations postgres "$dsn" up
  )
}

app="${APP:-}"
if [ -n "$app" ]; then
  migrate_one "$app"
else
  while IFS= read -r app; do
    if [ -n "$app" ]; then
      migrate_one "$app"
    fi
  done < <(migrating_apps "$root")
fi