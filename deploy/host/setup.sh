#!/bin/sh
set -eu

stage="${1:?usage: setup.sh base|ssh|secrets <admin user>}"
admin="${2:?usage: setup.sh base|ssh|secrets <admin user>}"
here="$(cd "$(dirname "$0")" && pwd)"
export DEBIAN_FRONTEND=noninteractive

say() { printf '%-28s %s\n' "$1" "$2"; }

place() {
  if [ -f "$2" ] && cmp -s "$1" "$2"; then
    return 1
  fi
  install -D -m "$3" "$1" "$2"
}

admin_user() {
  if id "$admin" >/dev/null 2>&1; then
    say "user $admin" "present"
  else
    adduser --disabled-password --gecos "" "$admin" >/dev/null
    say "user $admin" "created"
  fi
  usermod -aG sudo "$admin"
  rule="/etc/sudoers.d/90-rea-$admin"
  printf '%s ALL=(ALL) NOPASSWD:ALL\n' "$admin" >"$rule.new"
  chmod 0440 "$rule.new"
  visudo -cqf "$rule.new"
  if place "$rule.new" "$rule" 0440; then say "sudo for $admin" "written"; else say "sudo for $admin" "unchanged"; fi
  rm -f "$rule.new"
  home="$(getent passwd "$admin" | cut -d: -f6)"
  install -d -o "$admin" -g "$admin" -m 0700 "$home/.ssh"
  keys="$home/.ssh/authorized_keys"
  touch "$keys"
  added=0
  while IFS= read -r key; do
    [ -n "$key" ] || continue
    grep -qxF "$key" "$keys" || { printf '%s\n' "$key" >>"$keys"; added=$((added + 1)); }
  done
  chown "$admin:$admin" "$keys"
  chmod 0600 "$keys"
  say "authorized keys" "$added added"
}

apt_sources() {
  install -m 0755 -d /etc/apt/keyrings
  [ -s /etc/apt/keyrings/docker.asc ] || curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  [ -s /usr/share/keyrings/gvisor-archive-keyring.gpg ] || curl -fsSL https://gvisor.dev/archive.key | gpg --dearmor --yes -o /usr/share/keyrings/gvisor-archive-keyring.gpg
  codename="$(. /etc/os-release && printf '%s' "$VERSION_CODENAME")"
  printf 'deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu %s stable\n' "$codename" >/tmp/docker.list
  printf 'deb [arch=amd64 signed-by=/usr/share/keyrings/gvisor-archive-keyring.gpg] https://storage.googleapis.com/gvisor/releases release main\n' >/tmp/gvisor.list
  changed=0
  place /tmp/docker.list /etc/apt/sources.list.d/docker.list 0644 && changed=1
  place /tmp/gvisor.list /etc/apt/sources.list.d/gvisor.list 0644 && changed=1
  rm -f /tmp/docker.list /tmp/gvisor.list
  if [ "$changed" = 1 ] || [ ! -x /usr/bin/runsc ] || ! command -v docker >/dev/null; then
    apt-get update -qq
  fi
  apt-get install -y -qq docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin runsc \
    fail2ban ufw unattended-upgrades jq sqlite3 curl rsync >/dev/null
  say "packages" "installed"
}

docker_daemon() {
  if place "$here/daemon.json" /etc/docker/daemon.json 0644; then
    systemctl restart docker
    say "docker daemon.json" "written, docker restarted"
  else
    say "docker daemon.json" "unchanged"
  fi
  systemctl enable --now docker >/dev/null 2>&1
  usermod -aG docker "$admin"
  docker info --format '{{json .Runtimes}}' | grep -q '"runsc"' || { say "runsc runtime" "MISSING"; exit 1; }
  say "runsc runtime" "registered"
}

firewall() {
  ufw default deny incoming >/dev/null
  ufw default allow outgoing >/dev/null
  ufw allow 22/tcp comment ssh >/dev/null
  ufw allow 80/tcp comment http >/dev/null
  ufw allow 443/tcp comment https >/dev/null
  ufw allow 443/udp comment http3 >/dev/null
  sandbox="${REA_SANDBOX_SUBNET:-172.30.251.0/24}"
  ufw insert 1 deny in from "$sandbox" comment sandbox >/dev/null 2>&1 || ufw deny in from "$sandbox" comment sandbox >/dev/null
  ufw --force enable >/dev/null
  say "ufw" "22 80 443 open, sandbox $sandbox denied, rest denied"
  if place "$here/fail2ban-sshd.local" /etc/fail2ban/jail.d/sshd.local 0644; then
    systemctl restart fail2ban
    say "fail2ban" "written, restarted"
  else
    say "fail2ban" "unchanged"
  fi
  systemctl enable --now fail2ban >/dev/null 2>&1
  if place "$here/20auto-upgrades" /etc/apt/apt.conf.d/20auto-upgrades 0644; then say "unattended upgrades" "written"; else say "unattended upgrades" "unchanged"; fi
}

directories() {
  install -d -m 0700 /etc/rea
  install -d -m 0755 /srv/rea /srv/rea/releases
  install -d -o 65532 -g 65532 -m 0700 /srv/rea/data
  say "directories" "ready"
}

harden_ssh() {
  sed "s/^AllowUsers .*/AllowUsers $admin/" "$here/sshd-hardening.conf" >/tmp/sshd-hardening.conf
  if place /tmp/sshd-hardening.conf /etc/ssh/sshd_config.d/00-hardening.conf 0644; then
    sshd -t
    systemctl reload ssh
    say "sshd hardening" "written, reloaded"
  else
    say "sshd hardening" "unchanged"
  fi
  rm -f /tmp/sshd-hardening.conf
}

secrets() {
  model_key="$(head -n 1 || true)"
  file=/etc/rea/secrets.env
  touch "$file"
  chmod 0600 "$file"
  if grep -q '^ZENMUX_API_KEY=.' "$file"; then
    say "model key" "kept"
  elif [ -n "$model_key" ]; then
    printf 'ZENMUX_API_KEY=%s\n' "$model_key" >>"$file"
    say "model key" "written"
  else
    say "model key" "MISSING (pass ZENMUX_API_KEY)"
  fi
  if grep -q '^REA_KEY_SEAL_SECRET=.' "$file"; then
    say "seal secret" "kept"
  else
    printf 'REA_KEY_SEAL_SECRET=%s\n' "$(openssl rand -hex 32)" >>"$file"
    say "seal secret" "generated"
  fi
  backup=/etc/rea/backup.env
  if [ -s "$backup" ]; then
    say "backup key" "kept"
  else
    (umask 077 && printf 'REA_BACKUP_KEY=%s\n' "$(openssl rand -hex 32)" >"$backup")
    say "backup key" "generated; copy it off this machine"
  fi
  chmod 0600 "$backup"
}

case "$stage" in
  base) admin_user; apt_sources; docker_daemon; firewall; directories ;;
  ssh) harden_ssh ;;
  secrets) secrets ;;
  *) printf 'unknown stage %s\n' "$stage" >&2; exit 2 ;;
esac
