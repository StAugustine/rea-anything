#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

[ "$#" -eq 1 ] || fail "usage: tools/restore.sh <backup file name under \$REA_DATA_DIR/backups>"
[ -n "${REA_BACKUP_KEY:-}" ] || fail "REA_BACKUP_KEY is not set"
export REA_DATA_DIR="${REA_DATA_DIR:-$root/data}"
export ZENMUX_API_KEY="${ZENMUX_API_KEY:-unused-by-restore}"

name="$(basename "$1")"
case "$name" in
  *.db.enc) ;;
  *) fail "$name does not look like a backup made by tools/backup.sh" ;;
esac
[ -f "$REA_DATA_DIR/backups/$name" ] || fail "no backup at $REA_DATA_DIR/backups/$name"
[ -z "$(docker compose ps -q 2>/dev/null)" ] || fail "the stack is running; stop it with docker compose down before restoring"

docker compose build -q api >/dev/null 2>&1 || fail "the api image could not be built"

aside=""
if [ -e "$REA_DATA_DIR/app.db" ]; then
  aside="$REA_DATA_DIR/before-restore-$(date -u +%Y%m%dT%H%M%SZ)"
  mkdir "$aside"
  for part in app.db app.db-wal app.db-shm; do
    [ ! -e "$REA_DATA_DIR/$part" ] || mv "$REA_DATA_DIR/$part" "$aside/$part"
  done
fi

if ! docker compose run --rm --no-deps -T -e REA_BACKUP_KEY api recover -db /data/app.db -out "/data/backups/$name"; then
  if [ -n "$aside" ]; then
    for part in app.db app.db-wal app.db-shm; do
      [ ! -e "$aside/$part" ] || mv "$aside/$part" "$REA_DATA_DIR/$part"
    done
    rmdir "$aside"
  fi
  fail "the restore did not complete; the previous database is back in place"
fi

printf 'restored %s\n' "$name"
[ -z "$aside" ] || printf 'the previous database was kept in %s\n' "$aside"
