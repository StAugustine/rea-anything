#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

commit="$(git rev-parse --verify "${1:-HEAD}^{commit}")"
release="$(git rev-parse --short=12 "$commit")"
host="${REA_DEPLOY_HOST:-contabo}"
dir="/srv/rea/releases/$release"

step() { printf '== %s\n' "$1"; }

if [ "${1:-HEAD}" = "HEAD" ] && [ -n "$(git status --porcelain)" ]; then
  printf 'working tree has uncommitted changes; deploy ships the commit %s only\n' "$release" >&2
fi

step "ship $release to $host"
git archive --format=tar "$commit" | ssh "$host" "sudo mkdir -p '$dir' && sudo tar -x -C '$dir'"

step "build and start"
ssh "$host" "sudo REA_RELEASE='$release' DIR='$dir' sh -s" <<'REMOTE'
set -eu
secrets=/etc/rea/secrets.env
[ -f "$secrets" ] || { printf 'missing %s\n' "$secrets" >&2; exit 1; }
install -d -o 65532 -g 65532 -m 0700 /srv/rea/data
cd "$DIR"
runner="rea-runner:$REA_RELEASE"
printf 'REA_RELEASE=%s\nREA_RUNNER_IMAGE=%s\n' "$REA_RELEASE" "$runner" >deploy/release.env
docker image inspect "$runner" >/dev/null 2>&1 || docker build -q -f runner/Dockerfile -t "$runner" . >/dev/null
install -m 0755 deploy/rea-compose /usr/local/bin/rea-compose
install -m 0755 deploy/backup.sh /usr/local/bin/rea-backup
install -m 0755 deploy/watch.sh /usr/local/bin/rea-watch
install -m 0644 deploy/rea-backup.service deploy/rea-backup.timer deploy/rea-watch.service deploy/rea-watch.timer /etc/systemd/system/
previous="$(readlink /srv/rea/current || true)"
ln -sfn "$DIR" /srv/rea/current
if ! { rea-compose build -q && rea-compose up -d --remove-orphans --wait --wait-timeout 180; }; then
  [ -z "$previous" ] || ln -sfn "$previous" /srv/rea/current
  printf 'deploy of %s failed; /srv/rea/current points back at %s, the containers were not rolled back\n' "$REA_RELEASE" "${previous:-nothing}" >&2
  exit 1
fi
systemctl daemon-reload
systemctl enable --now rea-backup.timer rea-watch.timer >/dev/null 2>&1
ls -1dt /srv/rea/releases/* | tail -n +6 | xargs -r rm -rf
rea-compose ps --format '{{.Service}} {{.Status}}'
REMOTE

site="$(sed -n 's/^REA_SITE_URL=//p' deploy/prod.env)"
step "check $site"
for attempt in 1 2 3 4 5 6 7 8 9 10 11 12; do
  code="$(curl -s -o /dev/null -w '%{http_code}' -m 20 "$site/api/queue" || true)"
  [ "$code" = "200" ] && break
  sleep 5
done
printf 'GET /api/queue -> %s after %s attempts\n' "$code" "$attempt"
[ "$code" = "200" ]
