#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"

usage() {
  echo "usage: tools/export-fixture.sh <app.db> <job-id>=<name> [<job-id>=<name> ...]" >&2
  exit 2
}

[ "$#" -ge 2 ] || usage
source_db="$1"
shift
[ -f "$source_db" ] || { echo "no database at $source_db" >&2; exit 1; }

for tool in sqlite3 curl jq go openssl; do
  command -v "$tool" >/dev/null || { echo "missing $tool" >&2; exit 1; }
done

work="$(mktemp -d)"
api_pid=""
cleanup() {
  [ -z "$api_pid" ] || kill "$api_pid" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

sqlite3 -readonly "$source_db" ".backup '$work/app.db'"

token="$(openssl rand -hex 32)"
owner="$(printf '%s' "$token" | openssl dgst -sha256 -r | cut -d' ' -f1)"
sqlite3 "$work/app.db" "update jobs set owner = '$owner'; update uploads set owner = '$owner';"

(cd "$root/server" && go build -o "$work/server" ./cmd/server)

port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
mkdir "$work/uploads"
"$work/server" api -addr "127.0.0.1:$port" -db "$work/app.db" -uploads "$work/uploads" -min-free-bytes 0 2>"$work/api.log" &
api_pid="$!"

ready=""
for _ in $(seq 1 50); do
  if curl -fsS "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.2
done
[ -n "$ready" ] || { cat "$work/api.log" >&2; echo "api did not start" >&2; exit 1; }

out_dir="$root/web/fixtures/jobs"
mkdir -p "$out_dir"

for pair in "$@"; do
  job="${pair%%=*}"
  name="${pair#*=}"
  [[ "$job" =~ ^[0-9a-f]{32}$ ]] || { echo "bad job id: $job" >&2; exit 1; }
  [[ "$name" =~ ^[a-z0-9][a-z0-9-]*$ ]] || { echo "bad fixture name: $name" >&2; exit 1; }
  curl -fsS -H "Authorization: Bearer $token" "http://127.0.0.1:$port/api/jobs/$job" | jq --sort-keys . >"$work/$name.json"
  jq -e '.id and .status and (.findings | type == "array")' "$work/$name.json" >/dev/null
  mv "$work/$name.json" "$out_dir/$name.json"
  echo "wrote web/fixtures/jobs/$name.json"
done
