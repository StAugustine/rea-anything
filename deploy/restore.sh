#!/bin/sh
set -eu

data=/srv/rea/data
drill=0
name=""
for argument in "$@"; do
  case "$argument" in
    --drill) drill=1 ;;
    *) name="$(basename "$argument")" ;;
  esac
done

fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

[ -n "$name" ] || fail "usage: rea-restore [--drill] <backup name under $data/backups>"
case "$name" in
  app-*.db.enc) ;;
  *) fail "$name does not look like a backup made by rea-backup" ;;
esac
[ -f "$data/backups/$name" ] || fail "no backup at $data/backups/$name"

set -a
. /etc/rea/backup.env
set +a

side="restore-$(date -u +%Y%m%dT%H%M%SZ)"
install -d -o 65532 -g 65532 -m 0700 "$data/$side"
trap 'rm -rf "$data/$side"' EXIT

rea-compose run --rm --no-deps -T -e REA_BACKUP_KEY api recover -db "/data/$side/app.db" -out "/data/backups/$name" </dev/null
[ "$(sqlite3 -readonly "$data/$side/app.db" 'PRAGMA integrity_check;')" = "ok" ] || fail "the restored database fails its integrity check"

if [ "$drill" = 1 ]; then
  for table in $(sqlite3 -readonly "$data/$side/app.db" "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name"); do
    printf '%-20s %s\n' "$table" "$(sqlite3 -readonly "$data/$side/app.db" "SELECT COUNT(*) FROM \"$table\"")"
  done
  printf 'drill passed: %s restores and checks out; nothing was replaced\n' "$name"
  exit 0
fi

rea-compose stop worker api </dev/null
aside="$data/before-restore-$(date -u +%Y%m%dT%H%M%SZ)"
install -d -o 65532 -g 65532 -m 0700 "$aside"
for part in app.db app.db-wal app.db-shm; do
  [ ! -e "$data/$part" ] || mv "$data/$part" "$aside/$part"
done
mv "$data/$side/app.db" "$data/app.db"
chown 65532:65532 "$data/app.db"

if ! rea-compose up -d --wait --wait-timeout 120 api worker </dev/null; then
  rea-compose stop worker api </dev/null || true
  rm -f "$data/app.db"
  for part in app.db app.db-wal app.db-shm; do
    [ ! -e "$aside/$part" ] || mv "$aside/$part" "$data/$part"
  done
  rea-compose up -d api worker </dev/null || true
  fail "the restored database did not come up; the previous one is back in place"
fi
printf 'restored %s; the previous database is in %s\n' "$name" "$aside"
