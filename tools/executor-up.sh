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
chmod 0711 "$samples"
chmod 0700 "$data"

step "runner $digest"
current="$(docker image inspect "$runner" --format '{{index .Config.Labels "rea.runner-digest"}}' 2>/dev/null || true)"
if [ "$current" != "$digest" ]; then
  docker build -q --build-arg REA_RUNNER_DIGEST="$digest" -f runner/Dockerfile -t "$runner" . >/dev/null
fi

compose() { REA_RUNNER_IMAGE="$runner" docker compose --env-file "$config" -f deploy/compose.executor.yaml "$@"; }
name="$(sed -n 's/^REA_EXECUTOR_NAME=//p' "$config")"
running() {
  containers="$(docker ps -q --filter "label=executor=$name" | wc -l)"
  fetching="$(find "$samples" -mindepth 1 -maxdepth 1 -type f | wc -l)"
  echo $((containers + fetching))
}

step "build"
compose build -q

step "wait for running analyses"
if [ "${REA_DEPLOY_FORCE:-0}" != "1" ]; then
  waited=0
  limit="${REA_DEPLOY_WAIT:-2700}"
  while [ "$(running)" != "0" ]; do
    [ "$waited" -ge "$limit" ] && fail "$(running) analyses still running on this executor after ${limit}s; not restarting (REA_DEPLOY_WAIT, REA_DEPLOY_FORCE=1)"
    [ $((waited % 60)) -eq 0 ] && printf 'waiting for %s running analyses to finish (%ss so far)\n' "$(running)" "$waited"
    sleep 20
    waited=$((waited + 20))
  done
fi

step "executor"
compose up -d --remove-orphans --wait --wait-timeout 120
compose ps --format '{{.Service}} {{.Status}}'
