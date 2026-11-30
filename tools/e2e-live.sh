#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

sample="${1:-samples/apk/org.woheller69.level_35.apk}"
base="${REA_LIVE_URL:-$(sed -n 's/^REA_SITE_URL=//p' deploy/prod.env)}"
host="${REA_DEPLOY_HOST:-contabo}"
job_timeout="${REA_E2E_TIMEOUT_SECONDS:-1500}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

[ -f "$sample" ] || { printf 'usage: tools/e2e-live.sh [sample]; %s is missing (tools/fetch-samples.sh --only apk)\n' "$sample" >&2; exit 2; }

step() { printf '== %s\n' "$1"; }
fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

expect_status() {
  want="$1"
  shift
  got="$(curl -s -o /dev/null -w '%{http_code}' "$@")"
  [ "$got" = "$want" ] || fail "expected HTTP $want, got $got: $*"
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
  ssh "$host" "sudo rea-compose exec -T api /usr/local/bin/server $1 -db /data/app.db -job $2" >/dev/null 2>&1 || fail "server $1 -job $2"
}

step "tls and redirect"
expect_status 200 "$base/"
expect_status 308 "http://${base#https://}/"
curl -s "$base/robots.txt" | grep -q '^Disallow: /$' || fail "robots.txt does not keep the site out of search engines"

step "upload"
code="$(curl -s -o "$work/upload.json" -w '%{http_code}' -F "file=@$sample" "$base/api/uploads")"
[ "$code" = "201" ] || fail "upload returned $code: $(cat "$work/upload.json")"
job="$(jq -r '.job_id' "$work/upload.json")"
token="$(jq -r '.owner_token' "$work/upload.json")"
printf 'job %s\n' "$job"

step "private by default"
expect_status 404 "$base/api/jobs/$job"

step "sandbox runs under runsc"
runtime=""
deadline=$(( $(date +%s) + 300 ))
while [ -z "$runtime" ] && [ "$(date +%s)" -lt "$deadline" ]; do
  runtime="$(ssh "$host" "docker ps --filter name=rea-job-$job --format '{{.ID}}' | head -1 | xargs -r docker inspect -f '{{.HostConfig.Runtime}}'" 2>/dev/null || true)"
  [ -n "$runtime" ] || sleep 3
done
[ "$runtime" = "runsc" ] || fail "sandbox runtime is \"$runtime\", expected runsc"

step "wait for analysis"
status=queued
deadline=$(( $(date +%s) + job_timeout ))
while [ "$(date +%s)" -lt "$deadline" ]; do
  curl -s -H "Authorization: Bearer $token" "$base/api/jobs/$job" >"$work/job.json"
  status="$(jq -r '.status' "$work/job.json")"
  [ "$status" = "queued" ] || [ "$status" = "running" ] || break
  sleep 10
done
[ "$status" = "completed" ] || fail "job ended as $status: $(jq -r '.error // ""' "$work/job.json")"
printf 'findings %s, steps %s, spent $%s\n' "$(jq '.findings | length' "$work/job.json")" "$(jq -r '.steps' "$work/job.json")" "$(jq -r '.spent_usd' "$work/job.json")"

step "publish and cache headers"
[ "$(publish "$token" "$job")" = "200" ] || fail "publish failed"
expect_status 200 "$base/jobs/$job/report"
expect_cache "public, s-maxage=300" "$base/jobs/$job/report"
expect_cache "private, no-store" "$base/api/jobs/$job"
curl -s "$base/api/public" | jq -e --arg id "$job" '.jobs | map(.id) | index($id) != null' >/dev/null || fail "job missing from the public list"

step "takedown and restore"
moderate takedown "$job"
expect_status 404 "$base/api/jobs/$job"
[ "$(publish "$token" "$job")" = "403" ] || fail "a taken-down report was published again"
moderate restore "$job"
[ "$(publish "$token" "$job")" = "200" ] || fail "a restored report could not be published"

step "delete"
expect_status 204 -X DELETE -H "Authorization: Bearer $token" "$base/api/jobs/$job"
expect_status 404 "$base/jobs/$job/report"

printf 'e2e-live passed: %s\n' "$job"
