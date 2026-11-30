#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

mode="run"
case "${1:-}" in
  --lost|--fallback) mode="${1#--}"; shift ;;
esac
sample="${1:-samples/apk/org.woheller69.level_35.apk}"
base="${REA_LIVE_URL:-$(sed -n 's/^REA_SITE_URL=//p' deploy/prod.env)}"
host="${REA_DEPLOY_HOST:-contabo}"
config="${REA_EXECUTOR_ENV:-$HOME/.config/rea/executor.env}"
name="$(sed -n 's/^REA_EXECUTOR_NAME=//p' "$config")"
job_timeout="${REA_E2E_TIMEOUT_SECONDS:-1500}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

[ -f "$sample" ] || { printf 'usage: tools/e2e-remote.sh [--lost|--fallback] [sample]; %s is missing\n' "$sample" >&2; exit 2; }

step() { printf '== %s\n' "$1"; }
fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }
executor() { docker compose --env-file "$config" -f deploy/compose.executor.yaml "$@"; }
remote_container() { docker ps --filter "label=executor=$name" --filter "label=job=$1" --format '{{.ID}}' | head -1; }
host_container() { ssh "$host" "docker ps --filter name=rea-job-$1 --format '{{.ID}}' | head -1"; }

wait_for() {
  what="$1"; seconds="$2"; shift 2
  deadline=$(( $(date +%s) + seconds ))
  while [ "$(date +%s)" -lt "$deadline" ]; do
    found="$("$@" || true)"
    [ -n "$found" ] && { printf '%s\n' "$found"; return 0; }
    sleep 2
  done
  fail "$what did not happen within ${seconds}s"
}

job_status() {
  curl -s -H "Authorization: Bearer $token" "$base/api/jobs/$job" >"$work/job.json"
  jq -r '.status' "$work/job.json"
}

wait_done() {
  deadline=$(( $(date +%s) + job_timeout ))
  while [ "$(date +%s)" -lt "$deadline" ]; do
    status="$(job_status)"
    [ "$status" = "queued" ] || [ "$status" = "running" ] || { printf '%s\n' "$status"; return 0; }
    sleep 5
  done
  fail "job $job still $status after ${job_timeout}s"
}

upload() {
  if [ -n "${REA_E2E_UPLOAD_FROM_HOST:-}" ]; then
    scp -q "$sample" "$host:/tmp/e2e-remote-sample"
    code="$(ssh "$host" "curl -s -o /tmp/e2e-remote-upload.json -w '%{http_code}' -H 'X-Publish-Result: agreed' -F file=@/tmp/e2e-remote-sample '$base/api/uploads?rerun=1'; rm -f /tmp/e2e-remote-sample")"
    ssh "$host" "cat /tmp/e2e-remote-upload.json; rm -f /tmp/e2e-remote-upload.json" >"$work/upload.json"
  else
    code="$(curl -s -o "$work/upload.json" -w '%{http_code}' -H 'X-Publish-Result: agreed' -F "file=@$sample" "$base/api/uploads?rerun=1")"
  fi
  [ "$code" = "201" ] || fail "upload returned $code: $(cat "$work/upload.json")"
  job="$(jq -r '.job_id' "$work/upload.json")"
  token="$(jq -r '.owner_token' "$work/upload.json")"
  printf 'job %s\n' "$job"
}

ledger_executor() {
  ssh "$host" "sudo grep -F '\"task\":\"$job\"' /srv/rea/data/spend.jsonl" | jq -r '.executor // "host"' | sort -u | tr '\n' ' '
}

if [ "$mode" = "fallback" ]; then
  step "executor stopped"
  executor stop executor >/dev/null
  trap 'executor start executor >/dev/null; rm -rf "$work"' EXIT
  sleep 70
  upload
  step "runs on the host"
  wait_for "a sandbox on $host" 300 host_container "$job" >/dev/null
  [ -z "$(remote_container "$job")" ] || fail "the job ran on the executor while it was stopped"
  status="$(wait_done)"
  [ "$status" = "completed" ] || fail "job ended as $status: $(jq -r '.error // ""' "$work/job.json")"
  printf 'ledger: %s\n' "$(ledger_executor)"
  printf 'e2e-remote fallback passed: %s\n' "$job"
  exit 0
fi

upload
step "runs on executor $name"
container="$(wait_for "a sandbox on executor $name" 300 remote_container "$job")"
docker inspect -f 'runtime {{.HostConfig.Runtime}}, network {{.HostConfig.NetworkMode}}, user {{.Config.User}}, read-only {{.HostConfig.ReadonlyRootfs}}' "$container"
[ -z "$(host_container "$job")" ] || fail "the job also has a sandbox on $host"

if [ "$mode" = "lost" ]; then
  step "executor disappears mid-run"
  sleep 20
  executor stop executor >/dev/null
  trap 'executor start executor >/dev/null; rm -rf "$work"' EXIT
  gone=""
  deadline=$(( $(date +%s) + 30 ))
  while [ "$(date +%s)" -lt "$deadline" ]; do
    [ -z "$(docker ps -q --filter "id=$container")" ] && { gone=yes; break; }
    sleep 1
  done
  [ "$gone" = "yes" ] || fail "the runner container outlived the executor"
  status="$(wait_done)"
  [ "$status" = "failed" ] || fail "job ended as $status, expected failed"
  printf 'error: %s\n' "$(jq -r '.error' "$work/job.json")"
  printf 'e2e-remote lost passed: %s\n' "$job"
  exit 0
fi

step "wait for analysis"
status="$(wait_done)"
[ "$status" = "completed" ] || fail "job ended as $status: $(jq -r '.error // ""' "$work/job.json")"
printf 'findings %s, steps %s, spent $%s\n' "$(jq '.findings | length' "$work/job.json")" "$(jq -r '.steps' "$work/job.json")" "$(jq -r '.spent_usd' "$work/job.json")"
[ "$(jq '.findings | length' "$work/job.json")" -gt 0 ] || fail "no findings"

step "ledger names the executor"
spent_on="$(ledger_executor)"
printf 'ledger: %s\n' "$spent_on"
[ "$spent_on" = "$name " ] || fail "ledger lines are not all from $name"

step "public page"
[ "$(curl -s -o /dev/null -w '%{http_code}' "$base/jobs/$job")" = "200" ] || fail "public page"
[ -z "$(ls -A "$(sed -n 's/^REA_EXECUTOR_SAMPLES=//p' "$config")")" ] || fail "a sample was left on the executor"
printf 'e2e-remote passed: %s\n' "$job"
