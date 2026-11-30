#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

usage="usage: tools/e2e-formats.sh [--set <name>] [--only <kind>] [--from <kind>]"
only=""
from=""
set_name=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --only) only="${2:?$usage}"; shift 2 ;;
    --set) set_name="${2:?$usage}"; shift 2 ;;
    --from) from="${2:?$usage}"; shift 2 ;;
    *) printf '%s\n' "$usage" >&2; exit 2 ;;
  esac
done

set_of() {
  case "$1" in
    *:\ *) candidate="${1%%: *}" ;;
    *) candidate="" ;;
  esac
  case "$candidate" in
    "" | *[!a-z0-9-]*) printf '' ;;
    *) printf '%s' "$candidate" ;;
  esac
}
[ -n "${ZENMUX_API_KEY:-}" ] || { printf 'ZENMUX_API_KEY is not set\n' >&2; exit 2; }

export REA_DATA_DIR="${REA_DATA_DIR:-$root/data}"
export REA_WEB_PORT="${REA_WEB_PORT:-3000}"
export REA_IP_HOURLY="${REA_IP_HOURLY:-500}"
export REA_IP_PLATFORM_DAILY="${REA_IP_PLATFORM_DAILY:-500}"
export REA_SITE_URL="${REA_SITE_URL:-http://localhost:$REA_WEB_PORT}"
runner_image="${REA_RUNNER_IMAGE:-rea-runner}"
min_findings="${REA_E2E_MIN_FINDINGS:-5}"
job_timeout="${REA_E2E_TIMEOUT_SECONDS:-900}"
run_limit="${REA_RUN_LIMIT_USD:-0.50}"
model_host="${REA_MODEL_HOST:-zenmux.ai:443}"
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

step "samples"
tools/fetch-samples.sh ${set_name:+--set "$set_name"} ${only:+--only "$only"}

step "runner image"
found=0
for _ in 1 2 3 4 5; do
  if docker image inspect "$runner_image" >/dev/null 2>"$work/inspect.err"; then
    found=1
    break
  fi
  sleep 2
done
[ "$found" = "1" ] || { cat "$work/inspect.err" >&2; fail "image $runner_image not found; build it with: docker build --build-arg REA_RUNNER_DIGEST=\"\$(tools/runner-digest.sh)\" -f runner/Dockerfile -t $runner_image ."; }

step "compose up"
mkdir -p "$REA_DATA_DIR"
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

analyze() {
  kind="$1"
  job="$2"
  token="$3"
  deadline=$(($(date +%s) + job_timeout))
  status=queued
  while [ "$(date +%s)" -lt "$deadline" ]; do
    curl -s -H "Authorization: Bearer $token" "$base/api/jobs/$job" >"$work/job.json"
    status="$(jq -r '.status' "$work/job.json")"
    [ "$status" = "queued" ] || [ "$status" = "running" ] || break
    sleep 3
  done
  [ "$status" = "completed" ] || fail "$kind: job ended as $status: $(jq -r '.error // ""' "$work/job.json")"
  findings="$(jq '.findings | length' "$work/job.json")"
  spent="$(jq -r '.spent_usd' "$work/job.json")"
  printf '%s: %s findings, %s steps, spent $%s\n' "$kind" "$findings" "$(jq -r '.steps' "$work/job.json")" "$spent"
  [ "$(jq -r '.upload.kind' "$work/job.json")" = "$kind" ] || fail "$kind: stored as $(jq -r '.upload.kind' "$work/job.json")"
  [ "$findings" -ge "$min_findings" ] || fail "$kind: only $findings findings, need $min_findings"
  jq -e '.overview.app_name | length > 0' "$work/job.json" >/dev/null || fail "$kind: overview is missing"
  jq -e --argjson limit "$run_limit" '.spent_usd <= $limit' "$work/job.json" >/dev/null || fail "$kind: spent $spent, over the $run_limit limit"
  if [ -n "${REA_E2E_SAVE_DIR:-}" ]; then
    mkdir -p "$REA_E2E_SAVE_DIR"
    cp "$work/job.json" "$REA_E2E_SAVE_DIR/$kind.json"
  fi
  expect="$(curl -s -o /dev/null -w '%{http_code}' -X DELETE -H "Authorization: Bearer $token" "$base/api/jobs/$job")"
  [ "$expect" = "204" ] || fail "$kind: could not delete the job afterwards ($expect)"
}

refused() {
  kind="$1"
  job="$2"
  token="$3"
  reason="$4"
  status=queued
  for _ in $(seq 1 90); do
    curl -s -H "Authorization: Bearer $token" "$base/api/jobs/$job" >"$work/job.json"
    status="$(jq -r '.status' "$work/job.json")"
    [ "$status" = "queued" ] || [ "$status" = "running" ] || break
    sleep 2
  done
  [ "$status" = "failed" ] || fail "$kind: expected a refusal, the job ended as $status"
  jq -e --arg reason "$reason" '(.error | startswith($reason)) and .spent_usd == 0 and .steps == 0' "$work/job.json" >/dev/null \
    || fail "$kind: not refused cleanly: $(jq -c '{error, spent_usd, steps}' "$work/job.json")"
  printf '%s: refused before any model call (%s)\n' "$kind" "$(jq -r '.error' "$work/job.json")"
}

analyzed=0
recognized=0
declined=0
tab="$(printf '\t')"
while IFS="$tab" read -r kind file sha256 license url purpose; do
  [ "$kind" = "kind" ] && continue
  [ -n "$kind" ] || continue
  [ -z "$only" ] || [ "$only" = "$kind" ] || continue
  [ "$(set_of "$purpose")" = "$set_name" ] || continue
  [ "$from" != "$kind" ] || from=""
  [ -z "$from" ] || continue
  step "$kind: $file"
  code="$(curl -s -o "$work/upload.json" -w '%{http_code}' -H 'X-Publish-Result: agreed' -F "file=@samples/$kind/$file" "$base/api/uploads?rerun=1")"
  case "$code" in
    201)
      case "$purpose" in
        *"expected to be refused as source code"*)
          refused "$kind" "$(jq -r '.job_id' "$work/upload.json")" "$(jq -r '.owner_token' "$work/upload.json")" "the archive holds source code"
          declined=$((declined + 1))
          ;;
        *)
          analyze "$kind" "$(jq -r '.job_id' "$work/upload.json")" "$(jq -r '.owner_token' "$work/upload.json")"
          analyzed=$((analyzed + 1))
          ;;
      esac
      ;;
    415)
      seen="$(jq -r '.kind' "$work/upload.json")"
      [ "$seen" = "$kind" ] || fail "$kind: the upload was recognized as \"$seen\""
      [ -z "$only" ] || fail "$kind is recognized but not accepted for analysis yet (supported: $(jq -r '.supported | join(", ")' "$work/upload.json"))"
      printf '%s: recognized, not accepted for analysis yet\n' "$kind"
      recognized=$((recognized + 1))
      ;;
    *)
      fail "$kind: upload returned $code: $(cat "$work/upload.json")"
      ;;
  esac
done <samples.lock

[ "$analyzed" -gt 0 ] || [ "$recognized" -gt 0 ] || [ "$declined" -gt 0 ] || fail "no sample matched${only:+ kind $only}${set_name:+ in set $set_name}"

if [ -z "$set_name" ] && { [ -z "$only" ] || [ "$only" = "zip" ]; }; then
  step "zip without a program"
  printf 'nothing to analyze here\n' >"$work/notes.txt"
  (cd "$work" && zip -q empty.zip notes.txt)
  code="$(curl -s -o "$work/empty-upload.json" -w '%{http_code}' -H 'X-Publish-Result: agreed' -F "file=@$work/empty.zip" "$base/api/uploads?rerun=1")"
  if [ "$code" = "201" ]; then
    empty_job="$(jq -r '.job_id' "$work/empty-upload.json")"
    empty_token="$(jq -r '.owner_token' "$work/empty-upload.json")"
    status=queued
    for _ in $(seq 1 60); do
      curl -s -H "Authorization: Bearer $empty_token" "$base/api/jobs/$empty_job" >"$work/empty-job.json"
      status="$(jq -r '.status' "$work/empty-job.json")"
      [ "$status" = "queued" ] || [ "$status" = "running" ] || break
      sleep 2
    done
    [ "$status" = "failed" ] || fail "a zip with no program ended as $status"
    jq -e '.error == "the archive contains no program that can be analyzed" and .spent_usd == 0 and .steps == 0' "$work/empty-job.json" >/dev/null \
      || fail "a zip with no program was not refused cleanly: $(jq -c '{error, spent_usd, steps}' "$work/empty-job.json")"
    printf 'zip without a program: refused before any model call\n'
  else
    [ -z "$only" ] || fail "zip uploads are not accepted ($code)"
    printf 'zip uploads are not accepted, skipped\n'
  fi
fi

step "egress"
docker compose logs --no-log-prefix egress-proxy >"$work/proxy.log" 2>&1
if grep -E ' (tunnel|denied|unreachable) ' "$work/proxy.log" | grep -v " tunnel $model_host\$" >"$work/other.log"; then
  cat "$work/other.log" >&2
  fail "the sandbox tried to reach something other than $model_host"
fi
if [ "$analyzed" -gt 0 ]; then
  grep -q " tunnel $model_host\$" "$work/proxy.log" || fail "no model traffic went through the egress proxy"
fi

step "sandbox cleanup"
leftover="$(docker ps -aq --filter "network=rea-sandbox" --filter "ancestor=$runner_image")"
[ -z "$leftover" ] || fail "runner containers left behind: $leftover"

printf 'e2e-formats passed: %s analyzed, %s recognized only, %s refused as expected\n' "$analyzed" "$recognized" "$declined"
