#!/usr/bin/env bash
# layout 脚本共享函数；由其他脚本 source，不直接执行。

# 项目名：go.mod module 末段（跳过 /vN），小写且非字母数字转下划线。
project_name() {
  local root="$1"
  sed -n 's/^module //p' "$root/go.mod" | head -n1 |
    awk -F/ '{n=NF; if (n>1 && $n ~ /^v[0-9]+$/) n--; print $n}' |
    tr '[:upper:]' '[:lower:]' |
    sed 's/[^a-z0-9]/_/g'
}

sanitize_db() {
  printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | sed 's/[^a-z0-9]/_/g'
}

app_env_prefix() {
  printf '%s' "$1" | tr '[:lower:]' '[:upper:]' | sed 's/[^A-Z0-9]/_/g; s/_*$//'
}

db_name_for() {
  printf '%s_%s' "$(project_name "$1")" "$(sanitize_db "$2")"
}

app_dsn_var() {
  printf '%s_DATABASE_DSN' "$(app_env_prefix "$1")"
}

# 查找应用目录；同时命中两层时返回空（应用名应全局唯一）。
app_dir_for() {
  local root="$1" app="$2" layer dir found=""
  for layer in service interface; do
    dir="$root/app/$layer/$app"
    if [ -d "$dir" ]; then
      if [ -n "$found" ]; then
        return 0
      fi
      found="$dir"
    fi
  done
  printf '%s' "$found"
}

unit_names() {
  local root="$1" layer d
  for layer in service interface; do
    for d in "$root/app/$layer"/*/; do
      [ -d "$d" ] || continue
      basename "${d%/}"
    done
  done
}

service_apps() {
  local root="$1" d
  for d in "$root/app/service"/*/; do
    [ -d "$d" ] || continue
    basename "${d%/}"
  done
}

interface_apps() {
  local root="$1" d
  for d in "$root/app/interface"/*/; do
    [ -d "$d" ] || continue
    basename "${d%/}"
  done
}

migrating_apps() {
  local root="$1" app
  while IFS= read -r app; do
    [ -n "$app" ] || continue
    if [ -d "$root/app/service/$app/migrations" ]; then
      printf '%s\n' "$app"
    fi
  done < <(service_apps "$root")
}

# 显式 DSN 是否已通过环境变量/shell/命令行/.env 提供。
explicit_dsn_set() {
  local var
  var="$(app_dsn_var "$1")"
  [ -n "${!var:-}" ]
}

# 没有外部 DSN、需要本地 compose 建库的迁移 app。
local_migrating_apps() {
  local root="$1" app
  while IFS= read -r app; do
    [ -n "$app" ] || continue
    if ! explicit_dsn_set "$app"; then
      printf '%s\n' "$app"
    fi
  done < <(migrating_apps "$root")
}

# 取 service app 的 DSN：显式 <APP>_DATABASE_DSN 优先，否则由 POSTGRES_* 派生。
app_dsn() {
  local root="$1" app="$2" var
  [ -d "$root/app/service/$app" ] || return 0
  var="$(app_dsn_var "$app")"
  if [ -n "${!var:-}" ]; then
    printf '%s' "${!var}"
    return 0
  fi
  if [ -n "${POSTGRES_USER:-}" ] && [ -n "${POSTGRES_HOST_PORT:-}" ]; then
    printf 'postgres://%s:%s@127.0.0.1:%s/%s?sslmode=disable' \
      "$POSTGRES_USER" "${POSTGRES_PASSWORD:-}" "$POSTGRES_HOST_PORT" "$(db_name_for "$root" "$app")"
  fi
}