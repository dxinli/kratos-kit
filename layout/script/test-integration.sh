#!/usr/bin/env bash
# 集成测试入口：按需起本地 postgres、跑 goose 迁移、带 -tags=integration 跑测试。
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib.sh
source "$script_dir/lib.sh"

root="${ROOT_DIR:?ROOT_DIR is required}"
read -r -a compose_cmd <<< "${COMPOSE:?COMPOSE is required}"
read -r -a go_cmd <<< "${GO:-go}"

mapfile -t migrating < <(migrating_apps "$root")
mapfile -t local_apps < <(local_migrating_apps "$root")
mapfile -t service_apps < <(service_apps "$root")
mapfile -t interface_apps < <(interface_apps "$root")

if [ "${#local_apps[@]}" -gt 0 ]; then
  "${compose_cmd[@]}" up -d --wait postgres
fi

for app in "${migrating[@]}"; do
  APP="$app" bash "$script_dir/migrate.sh"
done

if [ "${#service_apps[@]}" -eq 0 ] && [ "${#interface_apps[@]}" -eq 0 ]; then
  echo "===========> Integration tests: no apps, skipped"
  exit 0
fi

env_args=()
for app in "${service_apps[@]}"; do
  dsn="$(app_dsn "$root" "$app")"
  if [ -n "$dsn" ]; then
    env_args+=("$(app_dsn_var "$app")=$dsn")
  fi
done

cd "$root"
env "${env_args[@]}" "${go_cmd[@]}" test -tags=integration ./app/... -count=1