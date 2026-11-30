#!/bin/sh
set -eu

data=/srv/rea/data
env_value() { sed -n "s/^$1=//p" /srv/rea/current/deploy/prod.env | tail -1; }
daily_limit="$(env_value REA_DAILY_LIMIT_USD)"
min_free="${REA_MIN_FREE_BYTES:-2147483648}"
problems=0

warn() {
  problems=$((problems + 1))
  logger -t rea-watch -p user.warning "$1"
  printf 'WARN %s\n' "$1"
  [ ! -x /usr/local/bin/rea-notify ] || /usr/local/bin/rea-notify "$1" || true
}

over() { awk -v v="${1:-0}" -v t="$2" 'BEGIN { exit !(v > t) }'; }
under() { awk -v v="${1:-0}" -v t="$2" 'BEGIN { exit !(v < t) }'; }

api="$(docker ps -q --filter label=com.docker.compose.project=rea-prod --filter label=com.docker.compose.service=api | head -1)"
if [ -z "$api" ]; then
  warn "api container is not running"
else
  address="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "$api" | cut -d' ' -f1)"
  metrics="$(curl -fsS -m 10 "http://$address:9090/metrics" || true)"
  metric() { printf '%s\n' "$metrics" | awk -v name="$1" '$1 == name { print $2; exit }'; }
  if [ -z "$metrics" ]; then
    warn "api metrics are unreachable"
  else
    free="$(metric rea_upload_disk_free_bytes)"
    queued="$(metric rea_oldest_queued_seconds)"
    spent="$(metric rea_spend_today_usd_platform)"
    oldest="$(metric rea_oldest_upload_seconds)"
    if under "$free" "$((2 * min_free))"; then warn "upload disk free ${free} bytes is below twice the refusal threshold"; fi
    if over "$queued" 3600; then warn "oldest queued job has waited ${queued}s"; fi
    if [ -n "$daily_limit" ] && over "$spent" "$(awk -v l="$daily_limit" 'BEGIN { print 0.8 * l - 0.000001 }')"; then
      warn "platform spend today \$${spent} reached 80% of \$${daily_limit}"
    fi
    if over "$oldest" 25200; then warn "oldest stored upload is ${oldest}s old; expiry cleanup may not be running"; fi
  fi
fi

for mount in / /var/lib/docker; do
  used="$(df --output=pcent "$mount" 2>/dev/null | tail -1 | tr -dc 0-9)"
  if [ -n "$used" ] && [ "$used" -ge 85 ]; then warn "disk $mount is ${used}% full"; fi
done

for service in caddy edge web api worker egress-proxy socket-proxy; do
  state="$(docker ps -a --filter label=com.docker.compose.project=rea-prod --filter "label=com.docker.compose.service=$service" --format '{{.State}}' | head -1)"
  [ "$state" = "running" ] || warn "service $service is ${state:-missing}"
done

backup_limit="${REA_BACKUP_WARN_BYTES:-10737418240}"
backup_bytes="$(du -sb "$data/backups" 2>/dev/null | cut -f1)"
if over "$backup_bytes" "$backup_limit"; then warn "backups take ${backup_bytes} bytes, over ${backup_limit}; keep fewer or move them off the host"; fi

latest="$(find "$data/backups" -maxdepth 1 -name 'app-*.db.enc' -mmin -130 2>/dev/null | head -1)"
[ -n "$latest" ] || warn "no backup in the last two hours"

[ "$problems" -gt 0 ] || printf 'ok\n'
