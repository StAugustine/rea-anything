#!/bin/sh
set -eu

root="$(git rev-parse --show-toplevel)"
cd "$root"

target="${1:-}"
[ -n "$target" ] || { printf 'usage: tools/provision.sh <ssh target>\n  a new machine: tools/provision.sh root@203.0.113.7\n  afterwards:    tools/provision.sh contabo\n' >&2; exit 2; }
admin="${REA_ADMIN_USER:-ubuntu}"
hostpart="${target#*@}"

step() { printf '== %s\n' "$1"; }
fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

keys="$(ssh-add -L 2>/dev/null || true)"
case "$keys" in
  ssh-*|ecdsa-*|sk-*) ;;
  *) fail "no public key in ssh-agent; the admin user would have no way in once passwords are off" ;;
esac

fresh_login() {
  ssh -o ControlPath=none -o BatchMode=yes -o ConnectTimeout=15 "$admin@$hostpart" 'sudo -n true' >/dev/null 2>&1
}

step "ship host files to $target"
remote="$(COPYFILE_DISABLE=1 tar --no-xattrs -c -C deploy/host . | ssh "$target" 'd="$(mktemp -d)" && tar -x -C "$d" && printf "%s" "$d"')"
[ -n "$remote" ] || fail "could not copy deploy/host"

run_stage() {
  ssh "$1" "if [ \"\$(id -u)\" = 0 ]; then sh '$remote/setup.sh' $2 '$admin'; else sudo -n sh '$remote/setup.sh' $2 '$admin'; fi"
}

step "base: admin user, packages, docker and runsc, firewall"
printf '%s\n' "$keys" | run_stage "$target" base

step "check a fresh key login as $admin before touching sshd"
fresh_login || fail "$admin@$hostpart does not accept the agent's key with sudo; sshd was left as it was"

step "ssh hardening"
run_stage "$admin@$hostpart" ssh </dev/null

step "check a fresh key login again"
fresh_login || fail "$admin@$hostpart refused a fresh login after the sshd change; use the provider's console to undo /etc/ssh/sshd_config.d/00-hardening.conf"

step "secrets"
printf '%s\n' "${ZENMUX_API_KEY:-}" | run_stage "$admin@$hostpart" secrets

ssh "$admin@$hostpart" "rm -rf '$remote'"
printf 'provisioned %s; deploy with: REA_DEPLOY_HOST=%s tools/deploy.sh\n' "$hostpart" "$hostpart"
