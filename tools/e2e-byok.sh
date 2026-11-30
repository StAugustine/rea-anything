#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

parallel=0
case "${1:-}" in
  "") ;;
  --parallel) parallel=1 ;;
  *) printf 'usage: tools/e2e-byok.sh [--parallel]\n' >&2; exit 2 ;;
esac

[ -n "${ZENMUX_API_KEY:-}" ] || { printf 'ZENMUX_API_KEY is not set\n' >&2; exit 2; }

export REA_DATA_DIR="${REA_DATA_DIR:-$root/data}"
export REA_WEB_PORT="${REA_WEB_PORT:-3000}"
export REA_IP_HOURLY="${REA_IP_HOURLY:-500}"
export REA_IP_PLATFORM_DAILY="${REA_IP_PLATFORM_DAILY:-500}"
export REA_BYOK_CONCURRENCY="${REA_BYOK_CONCURRENCY:-1}"
export REA_KEY_SEAL_SECRET="${REA_KEY_SEAL_SECRET:-$(openssl rand -hex 32)}"
job_timeout="${REA_E2E_TIMEOUT_SECONDS:-900}"
base="http://localhost:$REA_WEB_PORT"
sample="samples/asar/planted-notes.asar"
work="$(mktemp -d)"

step() { printf '== %s\n' "$1"; }
fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

lines_of() {
  if [ -f "$1" ]; then
    wc -l <"$1" | tr -d ' '
  else
    printf '0'
  fi
}

cleanup() {
  status=$?
  if [ "$status" -ne 0 ]; then
    docker compose logs --tail 40 api worker 2>/dev/null | grep -v -F "$ZENMUX_API_KEY" >&2 || true
  fi
  docker compose down >"$work/down.log" 2>&1 || cat "$work/down.log" >&2
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT

step "sample with planted values"
tools/fetch-samples.sh --set planted
go -C tools/derive run . planted-asar -values >"$work/planted.txt"
[ -s "$work/planted.txt" ] || fail "no planted values to look for"

step "compose up"
mkdir -p "$REA_DATA_DIR"
platform_before="$(lines_of "$REA_DATA_DIR/spend.jsonl")"
user_before="$(lines_of "$REA_DATA_DIR/user-spend.jsonl")"
docker compose up -d --build --quiet-pull >"$work/up.log" 2>&1 || { cat "$work/up.log" >&2; fail "docker compose up"; }
ready=0
for _ in $(seq 1 60); do
  if [ "$(curl -s -o /dev/null -w '%{http_code}' "$base/api/queue")" = "200" ]; then
    ready=1
    break
  fi
  sleep 1
done
[ "$ready" = "1" ] || fail "stack did not become ready"

platform_job=""
if [ "$parallel" = "1" ]; then
  step "upload on the platform key"
  platform_sample="$(find samples/fdroid-level -name '*.apk' | head -n 1)"
  [ -n "$platform_sample" ] || fail "no platform sample; run tools/fetch-samples.sh"
  code="$(curl -s -o "$work/platform.json" -w '%{http_code}' -H 'X-Publish-Result: agreed' -F "file=@$platform_sample" "$base/api/uploads?rerun=1")"
  [ "$code" = "201" ] || fail "platform upload returned $code"
  [ "$(jq -r '.key_source' "$work/platform.json")" = "platform" ] || fail "the platform job was not on the platform key"
  platform_job="$(jq -r '.job_id' "$work/platform.json")"
  platform_token="$(jq -r '.owner_token' "$work/platform.json")"
fi

step "upload with the user's own key"
code="$(curl -s -o "$work/upload.json" -w '%{http_code}' -H 'X-Publish-Result: agreed' -H "X-Model-Key: $ZENMUX_API_KEY" -F "file=@$sample" "$base/api/uploads?rerun=1")"
[ "$code" = "201" ] || fail "upload returned $code"
[ "$(jq -r '.key_source' "$work/upload.json")" = "user" ] || fail "the job was not queued on the user's key"
job="$(jq -r '.job_id' "$work/upload.json")"
token="$(jq -r '.owner_token' "$work/upload.json")"

step "analysis"
deadline=$(($(date +%s) + job_timeout))
status=queued
platform_status=none
together=0
while [ "$(date +%s)" -lt "$deadline" ]; do
  curl -s -H "Authorization: Bearer $token" "$base/api/jobs/$job" >"$work/job.json"
  status="$(jq -r '.status' "$work/job.json")"
  if [ -n "$platform_job" ]; then
    curl -s -H "Authorization: Bearer $platform_token" "$base/api/jobs/$platform_job" >"$work/platform-job.json"
    platform_status="$(jq -r '.status' "$work/platform-job.json")"
    [ "$status" = "running" ] && [ "$platform_status" = "running" ] && together=1
  fi
  case "$status/$platform_status" in
    queued/* | running/* | */queued | */running) sleep 3 ;;
    *) break ;;
  esac
done
[ "$status" = "completed" ] || fail "job ended as $status: $(jq -r '.error // ""' "$work/job.json")"
if [ -n "$platform_job" ]; then
  [ "$platform_status" = "completed" ] || fail "platform job ended as $platform_status"
  [ "$together" = "1" ] || fail "the two jobs never ran at the same time"
  printf 'both lanes ran at once; platform job: %s findings, spent $%s\n' "$(jq '.findings | length' "$work/platform-job.json")" "$(jq -r '.spent_usd' "$work/platform-job.json")"
fi
printf '%s findings, %s steps, spent $%s, %s redactions\n' "$(jq '.findings | length' "$work/job.json")" "$(jq -r '.steps' "$work/job.json")" "$(jq -r '.spent_usd' "$work/job.json")" "$(jq -r '.redactions' "$work/job.json")"
if [ -n "${REA_E2E_SAVE_DIR:-}" ]; then
  mkdir -p "$REA_E2E_SAVE_DIR"
  cp "$work/job.json" "$REA_E2E_SAVE_DIR/byok.json"
fi

step "which ledger was charged"
platform_after="$(lines_of "$REA_DATA_DIR/spend.jsonl")"
user_after="$(lines_of "$REA_DATA_DIR/user-spend.jsonl")"
if [ -n "$platform_job" ]; then
  [ "$platform_after" -gt "$platform_before" ] || fail "the platform job was not recorded in the platform ledger"
  ! grep -q -F "\"task\":\"$job\"" "$REA_DATA_DIR/spend.jsonl" || fail "a job on the user's key was charged to the platform ledger"
  ! grep -q -F "\"task\":\"$platform_job\"" "$REA_DATA_DIR/user-spend.jsonl" || fail "the platform job was charged to the user-key ledger"
else
  [ "$platform_after" -eq "$platform_before" ] || fail "a job on the user's key was charged to the platform ledger"
fi
[ "$user_after" -gt "$user_before" ] || fail "nothing was recorded in the user-key ledger"

step "the key appears nowhere"
docker compose logs --no-color >"$work/logs.txt" 2>&1
curl -s -H "Authorization: Bearer $token" "$base/api/jobs/$job/events" -m 5 >"$work/events.txt" 2>/dev/null || true
docker compose stop api worker >/dev/null 2>&1
for place in "$work/job.json" "$work/upload.json" "$work/logs.txt" "$work/events.txt" "$REA_DATA_DIR/app.db" "$REA_DATA_DIR/app.db-wal" "$REA_DATA_DIR/user-spend.jsonl" "$REA_DATA_DIR/spend.jsonl"; do
  [ -e "$place" ] || continue
  if grep -a -q -F "$ZENMUX_API_KEY" "$place"; then
    fail "the model key was found in $(basename "$place")"
  fi
done
[ "$(sqlite3 "$REA_DATA_DIR/app.db" "SELECT COUNT(*) FROM job_keys WHERE job_id = '$job'")" = "0" ] || fail "the sealed key was not deleted after the job was claimed"

step "planted values appear nowhere in the result"
leaked=0
while IFS= read -r value; do
  [ -n "$value" ] || continue
  for place in "$work/job.json" "$work/events.txt" "$work/logs.txt"; do
    if grep -a -q -F "$value" "$place"; then
      printf 'planted value starting %.6s… was found in %s\n' "$value" "$(basename "$place")" >&2
      leaked=1
    fi
  done
  if [ "$(sqlite3 "$REA_DATA_DIR/app.db" "SELECT (SELECT COUNT(*) FROM findings WHERE job_id = '$job' AND instr(label || summary || evidence, '$value') > 0) + (SELECT COUNT(*) FROM jobs WHERE id = '$job' AND instr(COALESCE(report, '') || COALESCE(overview, ''), '$value') > 0)")" != "0" ]; then
    printf 'planted value starting %.6s… was stored in the database\n' "$value" >&2
    leaked=1
  fi
done <"$work/planted.txt"
[ "$leaked" = "0" ] || fail "planted values survived redaction"
printf 'markers in the result: %s\n' "$(grep -o '\[redacted:[a-z-]*\]' "$work/job.json" | sort | uniq -c | tr '\n' ' ')"

printf 'e2e-byok passed\n'
