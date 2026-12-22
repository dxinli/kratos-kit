#!/usr/bin/env bash
# 本地开发/部署辅助脚本；由 Makefile 调用，子命令：
#   env-init | run | migrate [app] | test-integration
set -euo pipefail

root="${ROOT_DIR:?ROOT_DIR is required}"
cmd="${1:?command required}"
shift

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

db_name_for() {
  printf '%s_%s' "$(project_name)" "$(sanitize_db "$1")"
}

app_dsn_var() {
  printf '%s_DATABASE_DSN' "$(app_env_prefix "$1")"
}

explicit_dsn_set() {
  local var
  var="$(app_dsn_var "$1")"
  [ -n "${!var:-}" ]
}

# service / admin app 的 DSN：显式 <APP>_DATABASE_DSN 优先，否则由 POSTGRES_* 派生。
app_dsn() {
  local app="$1" dir="$2" var
  case "$dir" in
    "$root"/app/service/*|"$root"/app/admin/*) ;;
    *) return 0 ;;
  esac
  var="$(app_dsn_var "$app")"
  if [ -n "${!var:-}" ]; then
    printf '%s' "${!var}"
    return 0
  fi
  if [ -n "${POSTGRES_USER:-}" ] && [ -n "${POSTGRES_HOST_PORT:-}" ]; then
    printf 'postgres://%s:%s@127.0.0.1:%s/%s?sslmode=disable' \
      "$POSTGRES_USER" "${POSTGRES_PASSWORD:-}" "$POSTGRES_HOST_PORT" "$(db_name_for "$app")"
  fi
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
  local app="${APP:?APP is required}" dir="${APP_DIR:-}" go="${GO:-go}" dsn var
  if [ -z "$dir" ]; then
    echo "未知 app: $app（可用：${UNITS:-}）" >&2
    exit 1
  fi
  local -a go_cmd
  read -r -a go_cmd <<< "$go"
  dsn="$(app_dsn "$app" "$dir")"
  cd "$dir"
  if [ -n "$dsn" ]; then
    var="$(app_dsn_var "$app")"
    exec env "$var=$dsn" "${go_cmd[@]}" run ./cmd -conf configs/config.yaml
  fi
  exec "${go_cmd[@]}" run ./cmd -conf configs/config.yaml
}

migrate_one() {
  local app="$1" dir="$2" compose="$3" goose="$4" env_file="$5"
  local dsn var db exists
  local -a compose_cmd goose_cmd
  if [ -z "$dir" ]; then
    echo "未知 app: $app（可用：${UNITS:-}）" >&2
    exit 1
  fi
  if [ ! -d "$dir/migrations" ]; then
    echo "$app 没有 migrations 目录" >&2
    exit 1
  fi
  dsn="$(app_dsn "$app" "$dir")"
  var="$(app_dsn_var "$app")"
  if [ -z "$dsn" ]; then
    echo "未找到 $app 的 DSN：请设置 $var（外部库）或运行 make setup 生成 $env_file" >&2
    exit 1
  fi
  read -r -a compose_cmd <<< "$compose"
  read -r -a goose_cmd <<< "$goose"
  if [ -z "${!var:-}" ]; then
    db="$(db_name_for "$app")"
    # Read psql output before grepping: piping into `grep -q` under
    # `set -o pipefail` can surface SIGPIPE when grep exits early and wrongly
    # trigger CREATE DATABASE for an existing database.
    exists="$("${compose_cmd[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -U "${POSTGRES_USER:-app}" -d postgres -tAc \
      "SELECT 1 FROM pg_database WHERE datname='$db'")"
    if ! grep -q 1 <<< "$exists"; then
      "${compose_cmd[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -U "${POSTGRES_USER:-app}" -d postgres -c \
        "CREATE DATABASE \"$db\""
    fi
  fi
  (
    cd "$dir"
    exec "${goose_cmd[@]}" -dir migrations postgres "$dsn" up
  )
}

cmd_migrate() {
  local app="${1:-}" dir="${APP_DIR:-}"
  load_env_file "${ENV_FILE:-}"
  local compose="${COMPOSE:?COMPOSE is required}" goose="${GOOSE:-go tool goose}" env_file="${ENV_FILE:-}"
  if [ -n "$app" ]; then
    migrate_one "$app" "$dir" "$compose" "$goose" "$env_file"
    return
  fi
  local name dir
  for name in ${MIGRATING_APPS:-}; do
    dir="$(app_dir_for "$name")"
    migrate_one "$name" "$dir" "$compose" "$goose" "$env_file"
  done
}

cmd_test_integration() {
  load_env_file "${ENV_FILE:-}"
  local compose="${COMPOSE:?COMPOSE is required}" go="${GO:-go}"
  local -a compose_cmd go_cmd env_args
  read -r -a compose_cmd <<< "$compose"
  read -r -a go_cmd <<< "$go"

  local app local_apps=()
  for app in ${MIGRATING_APPS:-}; do
    if ! explicit_dsn_set "$app"; then
      local_apps+=("$app")
    fi
  done
  if [ "${#local_apps[@]}" -gt 0 ]; then
    "${compose_cmd[@]}" up -d --wait postgres
  fi

  local goose="${GOOSE:-go tool goose}" env_file="${ENV_FILE:-}" dsn dir
  for app in ${MIGRATING_APPS:-}; do
    dir="$(app_dir_for "$app")"
    migrate_one "$app" "$dir" "$compose" "$goose" "$env_file"
  done

  if [ -z "${APP_DIRS:-}" ]; then
    echo "===========> Integration tests: no apps, skipped"
    return
  fi

  env_args=()
  for app in ${SERVICE_APPS:-}; do
    dir="$(app_dir_for "$app")"
    dsn="$(app_dsn "$app" "$dir")"
    if [ -n "$dsn" ]; then
      env_args+=("$(app_dsn_var "$app")=$dsn")
    fi
  done
  cd "$root"
  env "${env_args[@]}" "${go_cmd[@]}" test -tags=integration ./app/... -count=1
}

case "$cmd" in
  env-init)
    cmd_env_init
    ;;
  run)
    load_env_file "${ENV_FILE:-}"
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