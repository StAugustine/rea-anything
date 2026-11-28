#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

[ -n "${REA_BACKUP_KEY:-}" ] || fail "REA_BACKUP_KEY is not set (64 hexadecimal characters; make one with: openssl rand -hex 32)"
export REA_DATA_DIR="${REA_DATA_DIR:-$root/data}"
export ZENMUX_API_KEY="${ZENMUX_API_KEY:-unused-by-backup}"
[ -f "$REA_DATA_DIR/app.db" ] || fail "no database at $REA_DATA_DIR/app.db"

docker compose build -q api >/dev/null 2>&1 || fail "the api image could not be built"

name="app-$(date -u +%Y%m%dT%H%M%SZ).db.enc"
mkdir -p "$REA_DATA_DIR/backups"
docker compose run --rm --no-deps -T -e REA_BACKUP_KEY api backup -db /data/app.db -out "/data/backups/$name" \
  || fail "the backup did not complete"
[ -s "$REA_DATA_DIR/backups/$name" ] || fail "the backup file is missing or empty"
printf '%s\n' "$REA_DATA_DIR/backups/$name"
