#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

sample="${1:-${REA_SAMPLE_PATH:-}}"
[ -n "$sample" ] && [ -f "$sample" ] || { printf 'usage: tools/e2e.sh <path-to-apk>\n' >&2; exit 2; }
[ -n "${ZENMUX_API_KEY:-}" ] || { printf 'ZENMUX_API_KEY is not set\n' >&2; exit 2; }

export REA_DATA_DIR="${REA_DATA_DIR:-$root/data}"
export REA_WEB_PORT="${REA_WEB_PORT:-3000}"
export REA_IP_HOURLY="${REA_IP_HOURLY:-500}"
export REA_IP_PLATFORM_DAILY="${REA_IP_PLATFORM_DAILY:-500}"
export REA_SITE_URL="${REA_SITE_URL:-http://localhost:$REA_WEB_PORT}"
export REA_REPORT_URL="${REA_REPORT_URL:-https://github.com/example/rea-anything}"
runner_image="${REA_RUNNER_IMAGE:-rea-runner}"
runner_runtime="${REA_RUNNER_RUNTIME:-runc}"
egress="http://${REA_EGRESS_ADDRESS:-172.30.251.10}:3128"
min_findings="${REA_E2E_MIN_FINDINGS:-5}"
job_timeout="${REA_E2E_TIMEOUT_SECONDS:-600}"
base="http://localhost:$REA_WEB_PORT"
work="$(mktemp -d)"

step() { printf '== %s\n' "$1"; }
fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

cleanup() {
  status=$?
  if [ "$status" -ne 0 ]; then
    docker compose logs --tail 40 api worker egress-proxy >&2 || true
  fi
  if [ "${REA_E2E_KEEP:-0}" != "1" ]; then
    docker compose down >/dev/null 2>&1 || true
  fi
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT

expect_status() {
  want="$1"
  shift
  got="$(curl -s -o /dev/null -w '%{http_code}' "$@")"
  [ "$got" = "$want" ] || fail "expected HTTP $want, got $got: $*"
}

probe='const u=process.argv[1];fetch(u,{signal:AbortSignal.timeout(12000)}).then(r=>console.log("OK",r.status)).catch(()=>console.log("BLOCKED"))'

sandbox_fetch() {
  mode="$1"
  url="$2"
  if [ "$mode" = "proxied" ]; then
    docker run --rm --init --runtime "$runner_runtime" --network rea-sandbox \
      -e HTTPS_PROXY="$egress" -e HTTP_PROXY="$egress" -e NODE_USE_ENV_PROXY=1 \
      --entrypoint node "$runner_image" -e "$probe" "$url" | tail -1
  else
    docker run --rm --init --runtime "$runner_runtime" --network rea-sandbox --entrypoint node "$runner_image" -e "$probe" "$url" | tail -1
  fi
}

expect_cache() {
  want="$1"
  shift
  got="$(curl -s -o /dev/null -D - "$@" | tr -d '\r' | awk 'tolower($1) == "cache-control:" { sub(/^[^:]*: */, ""); print }')"
  [ "$got" = "$want" ] || fail "expected Cache-Control \"$want\", got \"$got\": $*"
}

publish() {
  curl -s -o /dev/null -w '%{http_code}' -X POST -H "Authorization: Bearer $1" -H 'Content-Type: application/json' \
    -d '{"visibility":"public"}' "$base/api/jobs/$2/visibility"
}

moderate() {
  docker compose exec -T api /usr/local/bin/server "$1" -db /data/app.db -job "$2" >"$work/moderate.log" 2>&1 \
    || { cat "$work/moderate.log" >&2; fail "server $1 -job $2"; }
}

stored_uploads() {
  find "$REA_DATA_DIR/uploads" -type f 2>/dev/null | wc -l | tr -d ' '
}

expect_blocked() {
  result="$(sandbox_fetch "$1" "$2")"
  [ "$result" = "BLOCKED" ] || fail "sandbox reached $2 ($1): $result"
}

step "runner image"
found=0
for _ in 1 2 3 4 5; do
  if docker image inspect "$runner_image" >/dev/null 2>"$work/inspect.err"; then
    found=1
    break
  fi
  sleep 2
done
[ "$found" = "1" ] || { cat "$work/inspect.err" >&2; fail "image $runner_image not found; build it with: docker build -f runner/Dockerfile -t $runner_image ."; }

step "compose up"
mkdir -p "$REA_DATA_DIR"
docker compose up -d --build --quiet-pull >"$work/up.log" 2>&1 || { cat "$work/up.log" >&2; fail "docker compose up"; }

step "wait for web and api"
ready=0
for _ in $(seq 1 60); do
  if [ "$(curl -s -o /dev/null -w '%{http_code}' "$base/api/queue")" = "200" ] && [ "$(curl -s -o /dev/null -w '%{http_code}' "$base/")" = "200" ]; then
    ready=1
    break
  fi
  sleep 1
done
[ "$ready" = "1" ] || fail "stack did not become ready"
expect_status 200 "$base/"

step "egress allowlist"
expect_blocked direct https://zenmux.ai/api/v1/models
expect_blocked direct https://1.1.1.1/
expect_blocked proxied https://example.com/
expect_blocked proxied http://zenmux.ai/
allowed="$(sandbox_fetch proxied https://zenmux.ai/api/v1/models)"
[ "$allowed" = "OK 200" ] || fail "sandbox could not reach ZenMux through the proxy: $allowed"

step "upload"
stored_before="$(stored_uploads)"
curl -s -o "$work/upload.json" -w '%{http_code}' -F "file=@$sample" "$base/api/uploads" >"$work/upload.code"
[ "$(cat "$work/upload.code")" = "201" ] || [ "$(cat "$work/upload.code")" = "200" ] || fail "upload returned $(cat "$work/upload.code"): $(cat "$work/upload.json")"
job="$(jq -r '.job_id' "$work/upload.json")"
token="$(jq -r '.owner_token' "$work/upload.json")"
[ -n "$job" ] && [ "$job" != "null" ] || fail "upload returned no job id"
[ -n "$token" ] && [ "$token" != "null" ] || fail "upload returned no owner token"
printf 'job %s\n' "$job"

step "private by default"
expect_status 404 "$base/api/jobs/$job"

step "event stream"
curl -s -N -m 20 -H "Authorization: Bearer $token" "$base/api/jobs/$job/events" >"$work/events.txt" 2>/dev/null || true
grep -q '^event: ' "$work/events.txt" || fail "event stream produced no events"

step "wait for analysis"
deadline=$(($(date +%s) + job_timeout))
status=queued
while [ "$(date +%s)" -lt "$deadline" ]; do
  curl -s -H "Authorization: Bearer $token" "$base/api/jobs/$job" >"$work/job.json"
  status="$(jq -r '.status' "$work/job.json")"
  [ "$status" = "queued" ] || [ "$status" = "running" ] || break
  sleep 3
done
[ "$status" = "completed" ] || fail "job ended as $status: $(jq -r '.error // ""' "$work/job.json")"
findings="$(jq '.findings | length' "$work/job.json")"
spent="$(jq -r '.spent_usd' "$work/job.json")"
printf 'findings %s, steps %s, spent $%s\n' "$findings" "$(jq -r '.steps' "$work/job.json")" "$spent"
[ "$findings" -ge "$min_findings" ] || fail "only $findings findings, need $min_findings"
jq -e '.overview.app_name | length > 0' "$work/job.json" >/dev/null || fail "overview is missing"

step "publish"
expect_status 404 "$base/api/jobs/$job"
expect_cache "private, no-store" "$base/jobs/$job/report"
expect_cache "private, no-store" -H "Cookie: rea_owner=$token" "$base/jobs/$job/report"
expect_status 200 -X POST -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"visibility":"public"}' "$base/api/jobs/$job/visibility"
expect_status 200 "$base/api/jobs/$job"
expect_status 200 "$base/jobs/$job/report"
curl -s "$base/api/public" | jq -e --arg id "$job" '.jobs | map(.id) | index($id) != null' >/dev/null || fail "job missing from the public list"

step "cache headers"
expect_cache "public, s-maxage=300" "$base/jobs/$job/report"
expect_cache "public, s-maxage=300" -H "Cookie: rea_owner=$token" "$base/jobs/$job/report"
expect_cache "public, s-maxage=300" "$base/jobs/$job/report/opengraph-image"
expect_cache "private, no-store" "$base/api/jobs/$job"

step "report link"
report_link="$REA_REPORT_URL/issues/new?template=report.yml&report-url=$(jq -rn --arg u "$REA_SITE_URL/jobs/$job/report" '$u | @uri')"
curl -s "$base/jobs/$job/report" | sed 's/&amp;/\&/g' >"$work/report.html"
grep -qF "href=\"$report_link\"" "$work/report.html" || fail "public report does not link to $report_link"
if curl -s -H "Cookie: rea_owner=$token" "$base/api/jobs/$job" | jq -e '.mine != true' >/dev/null; then
  fail "owner view is not marked as the owner's"
fi
expect_status 404 -X POST -H 'Content-Type: application/json' -d '{"reason":"on-site reports are gone"}' "$base/api/jobs/$job/reports"

step "sandbox cleanup"
leftover="$(docker ps -aq --filter "network=rea-sandbox" --filter "ancestor=$runner_image")"
[ -z "$leftover" ] || fail "runner containers left behind: $leftover"

step "takedown follows the sample"
docker compose stop worker >/dev/null 2>&1 || fail "could not stop the worker"
moderate takedown "$job"
expect_status 404 "$base/api/jobs/$job"
expect_cache "private, no-store" "$base/jobs/$job/report"
[ "$(publish "$token" "$job")" = "403" ] || fail "a taken-down report was published again"
curl -s -o "$work/again.json" -w '%{http_code}' -F "file=@$sample" "$base/api/uploads" >"$work/again.code"
[ "$(cat "$work/again.code")" = "201" ] || fail "second upload returned $(cat "$work/again.code"): $(cat "$work/again.json")"
again="$(jq -r '.job_id' "$work/again.json")"
again_token="$(jq -r '.owner_token' "$work/again.json")"
curl -s -H "Authorization: Bearer $again_token" "$base/api/jobs/$again" | jq -e '.taken_down == true' >/dev/null \
  || fail "a new upload of a taken-down sample is not marked"
[ "$(publish "$again_token" "$again")" = "403" ] || fail "a new upload of a taken-down sample could be published"

step "delete"
expect_status 404 -X DELETE "$base/api/jobs/$again"
expect_status 404 -X DELETE -H "Authorization: Bearer $token" "$base/api/jobs/$again"
expect_status 204 -X DELETE -H "Authorization: Bearer $again_token" "$base/api/jobs/$again"
expect_status 404 -H "Authorization: Bearer $again_token" "$base/api/jobs/$again"

step "restore"
moderate restore "$job"
expect_status 404 "$base/api/jobs/$job"
[ "$(publish "$token" "$job")" = "200" ] || fail "a restored report could not be published"
expect_status 200 "$base/api/jobs/$job"

step "delete a published report"
expect_status 204 -X DELETE -H "Authorization: Bearer $token" "$base/api/jobs/$job"
expect_status 404 -H "Authorization: Bearer $token" "$base/api/jobs/$job"
expect_status 404 "$base/jobs/$job/report"
curl -s "$base/api/public" | jq -e --arg id "$job" '.jobs | map(.id) | index($id) == null' >/dev/null || fail "deleted job is still in the public list"
curl -s -H "Authorization: Bearer $token" "$base/api/mine" | jq -e '.jobs | length == 0' >/dev/null || fail "deleted job is still in the owner's list"
[ "$(stored_uploads)" = "$stored_before" ] || fail "uploaded files were left behind: $(stored_uploads) stored, $stored_before before the run"

printf 'e2e passed\n'
