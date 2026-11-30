#!/bin/sh
set -eu

keep="${REA_BACKUP_KEEP:-48}"
data=/srv/rea/data
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
name="app-$stamp.db.enc"

set -a
. /etc/rea/backup.env
set +a

install -d -o 65532 -g 65532 -m 0700 "$data/backups"
rea-compose run --rm --no-deps -T -e REA_BACKUP_KEY api backup -db /data/app.db -out "/data/backups/$name" </dev/null
[ -s "$data/backups/$name" ]

for ledger in spend user-spend; do
  [ ! -f "$data/$ledger.jsonl" ] || install -o 65532 -g 65532 -m 0600 "$data/$ledger.jsonl" "$data/backups/$ledger-$stamp.jsonl"
done

for pattern in 'app-*.db.enc' 'spend-*.jsonl' 'user-spend-*.jsonl'; do
  find "$data/backups" -maxdepth 1 -name "$pattern" -printf '%T@ %p\n' | sort -rn | tail -n +"$((keep + 1))" | cut -d' ' -f2- | xargs -r rm -f
done
printf '%s\n' "$data/backups/$name"
