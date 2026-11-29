#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

out="${SHOTS_OUT:-$root/.shots/current}"
step_ms="${SHOTS_STEP_MS:-400}"
export PLAYWRIGHT_BROWSERS_PATH="$root/.tools/playwright"
work="$(mktemp -d)"
api_pid=""
web_pid=""

step() { printf '== %s\n' "$1"; }
fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

cleanup() {
  status=$?
  [ -z "$web_pid" ] || kill "$web_pid" 2>/dev/null || true
  [ -z "$api_pid" ] || kill "$api_pid" 2>/dev/null || true
  if [ "$status" -ne 0 ]; then
    tail -n 30 "$work"/*.log >&2 2>/dev/null || true
  fi
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT

free_port() {
  node -e 'const s = require("node:net").createServer(); s.listen(0, "127.0.0.1", () => { console.log(s.address().port); s.close(); });'
}

wait_for() {
  for _ in $(seq 1 120); do
    if [ "$(curl -s -o /dev/null -w '%{http_code}' "$1")" = "200" ]; then
      return 0
    fi
    sleep 0.5
  done
  return 1
}

step "playwright"
if [ ! -d tools/shots/node_modules/playwright ]; then
  npm ci --prefix tools/shots --ignore-scripts >"$work/npm.log" 2>&1 || fail "npm ci in tools/shots"
fi
(cd tools/shots && npx --no-install playwright install --only-shell chromium) >"$work/browser.log" 2>&1 || fail "install the Chromium headless shell"

step "fixture api"
api_port="$(free_port)"
(cd web && exec node fixtures/serve.ts --port "$api_port" --step-ms "$step_ms") >"$work/api.log" 2>&1 &
api_pid="$!"
wait_for "http://127.0.0.1:$api_port/healthz" || fail "the fixture api did not start"

step "web build"
web_port="$(free_port)"
export API_ORIGIN="http://127.0.0.1:$api_port"
export SITE_URL="http://localhost:$web_port"
export REPORT_URL="${REPORT_URL:-https://github.com/wquguru/rea-anything}"
(cd web && pnpm exec next build) >"$work/build.log" 2>&1 || fail "next build"

step "web"
(cd web && exec pnpm exec next start -p "$web_port") >"$work/web.log" 2>&1 &
web_pid="$!"
wait_for "http://localhost:$web_port/" || fail "the web server did not start"

step "screenshots"
rm -rf "$out"
mkdir -p "$out"
node tools/shots/shots.mjs "http://localhost:$web_port" "http://127.0.0.1:$api_port" "$root/web/fixtures" "$out" || fail "some pages did not render; see $out/report.json"

printf 'shots passed: %s\n' "$out"
