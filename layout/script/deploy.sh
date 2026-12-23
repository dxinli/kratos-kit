#!/usr/bin/env bash
# 本地开发/部署辅助脚本；由 Makefile 调用，子命令：
#   env-init | run | migrate [app] | test-integration
# 组件通过 deploy/compose/dev/*.env 提供默认环境变量，通过 deploy/compose/dev/*.sh
# 提供 DSN、本地依赖准备与迁移钩子；本脚本只做通用编排。
set -euo pipefail

root="${ROOT_DIR:?ROOT_DIR is required}"
cmd="${1:?command required}"
shift

# 组件钩子注册表；由 deploy/compose/dev/*.sh 追加。
KRATOS_DSN_HOOKS=()
KRATOS_ENV_HOOKS=()
KRATOS_PREPARE_HOOKS=()
KRATOS_MIGRATE_HOOKS=()
KRATOS_MIGRATE_APPLIES_HOOKS=()

# 加载 .env.<env>；已存在的环境变量优先（shell / 命令行）。
load_env_file() {
  local file="$1" line key value
  [ -f "$file" ] || return 0
  while IFS= read -r line || [ -n "$line" ]; do
    line="${line%$'\r'}"
    case "$line" in
      ''|'#'*) continue ;;
      *=*) ;;
      *) continue ;;
    esac
    key="${line%%=*}"
    value="${line#*=}"
    if [[ ! "$key" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then
      continue
    fi
    if [ -z "${!key+x}" ]; then
      export "$key=$value"
    fi
  done < "$file"
}

# 项目环境文件优先于组件默认值，shell/命令行环境变量优先级最高。
load_project_env() {
  local file
  load_env_file "${ENV_FILE:-}"
  for file in "$root"/deploy/compose/dev/*.env; do
    [ -f "$file" ] || continue
    load_env_file "$file"
  done
}

load_component_scripts() {
  local file
  for file in "$root"/deploy/compose/dev/*.sh; do
    [ -f "$file" ] || continue
    # shellcheck source=/dev/null
    . "$file"
  done
}

project_name() {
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

# 组件的环境变量钩子：每个已安装数据组件为 app 生成 KEY=VALUE 行。
app_env_args() {
  local app="$1" dir="$2" hook line
  case "$dir" in
    "$root"/app/service/*|"$root"/app/admin/*) ;;
    *) return 0 ;;
  esac
  if [ "${#KRATOS_ENV_HOOKS[@]}" -eq 0 ]; then
    return 0
  fi
  for hook in "${KRATOS_ENV_HOOKS[@]}"; do
    while IFS= read -r line; do
      [ -n "$line" ] && printf '%s\n' "$line"
    done < <("$hook" "$app" "$dir")
  done
}

# 迁移适用性由组件钩子判断（例如组件拥有 migrations 目录约定）。
app_migration_applies() {
  local dir="$1" hook
  if [ "${#KRATOS_MIGRATE_APPLIES_HOOKS[@]}" -eq 0 ]; then
    return 1
  fi
  for hook in "${KRATOS_MIGRATE_APPLIES_HOOKS[@]}"; do
    if "$hook" "$dir"; then
      return 0
    fi
  done
  return 1
}

# service / admin app 的 DSN 由已安装组件的 DSN 钩子派生。
app_dsn() {
  local app="$1" dir="$2" hook dsn
  case "$dir" in
    "$root"/app/service/*|"$root"/app/admin/*) ;;
    *) return 0 ;;
  esac
  if [ "${#KRATOS_DSN_HOOKS[@]}" -eq 0 ]; then
    return 0
  fi
  for hook in "${KRATOS_DSN_HOOKS[@]}"; do
    dsn="$("$hook" "$app" "$dir")"
    if [ -n "$dsn" ]; then
      printf '%s' "$dsn"
      return 0
    fi
  done
}

# 按应用名解析目录：应用名全局唯一，按 service / admin 查找。
app_dir_for() {
  local name="$1"
  if [ -d "$root/app/service/$name" ]; then
    printf '%s' "$root/app/service/$name"
  elif [ -d "$root/app/admin/$name" ]; then
    printf '%s' "$root/app/admin/$name"
  else
    printf '%s' "$root/app/service/$name"
  fi
}

cmd_env_init() {
  if [ ! -f "$root/.env.dev" ] && [ -f "$root/.env.example" ]; then
    cp "$root/.env.example" "$root/.env.dev"
    echo "已生成 .env.dev（来自 .env.example）"
  fi
}

cmd_run() {
  local app="${APP:?APP is required}" dir="${APP_DIR:-}" go="${GO:-go}" line
  if [ -z "$dir" ]; then
    echo "未知 app: $app（可用：${UNITS:-}）" >&2
    exit 1
  fi
  local -a go_cmd env_args
  read -r -a go_cmd <<< "$go"
  load_project_env
  env_args=()
  while IFS= read -r line; do
    [ -n "$line" ] && env_args+=("$line")
  done < <(app_env_args "$app" "$dir")
  cd "$dir"
  exec env "${env_args[@]}" "${go_cmd[@]}" run ./cmd -conf configs/config.yaml
}

migrate_one() {
  local app="$1" dir="$2" compose="$3"
  local hook dsn
  if [ -z "$dir" ]; then
    echo "未知 app: $app（可用：${UNITS:-}）" >&2
    exit 1
  fi
  if ! app_migration_applies "$dir"; then
    echo "===========> migrate $app: no applicable migrations, skipped"
    return 0
  fi
  if [ "${#KRATOS_PREPARE_HOOKS[@]}" -gt 0 ]; then
    for hook in "${KRATOS_PREPARE_HOOKS[@]}"; do
      "$hook" "$app" "$dir" "$compose"
    done
  fi
  dsn="$(app_dsn "$app" "$dir")"
  if [ -z "$dsn" ]; then
    echo "未找到 $app 的 DSN：请设置对应组件的环境变量（外部库）或安装提供本地依赖的组件并运行 make setup 生成 ${ENV_FILE:-.env.<env>}" >&2
    exit 1
  fi
  if [ "${#KRATOS_MIGRATE_HOOKS[@]}" -eq 0 ]; then
    echo "未找到 $app 的迁移实现：请安装提供迁移钩子的组件" >&2
    exit 1
  fi
  for hook in "${KRATOS_MIGRATE_HOOKS[@]}"; do
    "$hook" "$app" "$dir" "$dsn"
  done
}

cmd_migrate() {
  local app="${1:-}" dir="${APP_DIR:-}"
  load_project_env
  local compose="${COMPOSE:?COMPOSE is required}"
  if [ -n "$app" ]; then
    migrate_one "$app" "$dir" "$compose"
    return
  fi
  local name
  for name in ${SERVICE_APPS:-}; do
    dir="$(app_dir_for "$name")"
    migrate_one "$name" "$dir" "$compose"
  done
}

cmd_test_integration() {
  load_project_env
  local compose="${COMPOSE:?COMPOSE is required}" go="${GO:-go}"
  local -a go_cmd env_args
  read -r -a go_cmd <<< "$go"

  local dir app line
  for app in ${SERVICE_APPS:-}; do
    dir="$(app_dir_for "$app")"
    migrate_one "$app" "$dir" "$compose"
  done

  if [ -z "${APP_DIRS:-}" ]; then
    echo "===========> Integration tests: no apps, skipped"
    return
  fi

  env_args=()
  for app in ${SERVICE_APPS:-}; do
    dir="$(app_dir_for "$app")"
    while IFS= read -r line; do
      [ -n "$line" ] && env_args+=("$line")
    done < <(app_env_args "$app" "$dir")
  done
  cd "$root"
  env "${env_args[@]}" "${go_cmd[@]}" test -tags=integration ./app/... -count=1
}

load_component_scripts

case "$cmd" in
  env-init)
    cmd_env_init
    ;;
  run)
    cmd_run
    ;;
  migrate)
    cmd_migrate "$@"
    ;;
  test-integration)
    cmd_test_integration
    ;;
  *)
    echo "未知命令: $cmd" >&2
    exit 2
    ;;
esac
