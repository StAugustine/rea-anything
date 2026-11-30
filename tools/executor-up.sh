#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

config="${REA_EXECUTOR_ENV:-$HOME/.config/rea/executor.env}"
runner="rea-runner:executor"

step() { printf '== %s\n' "$1"; }
fail() { printf '%s\n' "$1" >&2; exit 1; }

[ -f "$config" ] || fail "missing $config (ZENMUX_API_KEY, REA_EXECUTOR_TOKEN, REA_EXECUTOR_NAME, REA_EXECUTOR_CONNECT, REA_EXECUTOR_SAMPLES)"
[ "$(stat -f %Lp "$config" 2>/dev/null || stat -c %a "$config")" = "600" ] || fail "$config must be mode 600"

digest="$(tools/runner-digest.sh)"
[ "$digest" = "$(tools/runner-digest.sh HEAD)" ] || fail "runner/, mcp-gate/, mcp-findings/ or unpack/ has uncommitted changes; the host would refuse this runner"

samples="$(sed -n 's/^REA_EXECUTOR_SAMPLES=//p' "$config")"
[ -n "$samples" ] || fail "REA_EXECUTOR_SAMPLES is not set in $config"
data="$(sed -n 's/^REA_EXECUTOR_DATA=//p' "$config")"
[ -n "$data" ] || fail "REA_EXECUTOR_DATA is not set in $config"
mkdir -p "$samples" "$data"
chmod 0755 "$samples"
chmod 0700 "$data"

step "runner $digest"
current="$(docker image inspect "$runner" --format '{{index .Config.Labels "rea.runner-digest"}}' 2>/dev/null || true)"
if [ "$current" != "$digest" ]; then
  docker build -q --build-arg REA_RUNNER_DIGEST="$digest" -f runner/Dockerfile -t "$runner" . >/dev/null
fi

step "executor"
REA_RUNNER_IMAGE="$runner" docker compose --env-file "$config" -f deploy/compose.executor.yaml up -d --build --remove-orphans --wait --wait-timeout 120
docker compose --env-file "$config" -f deploy/compose.executor.yaml ps --format '{{.Service}} {{.Status}}'
