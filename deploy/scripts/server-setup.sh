#!/usr/bin/env bash
#
# server-setup.sh — makes an empty Ubuntu 24.04 ready for the site
# (specs/009-deployment/contracts/operations.md).
#
#   server-setup.sh --admin NAME [--deploy-key 'ssh-ed25519 AAAA…']
#
# Started as root, on the server's console or over SSH with a key. Afterwards
# nobody signs in as root or with a password: the person signs in as NAME with
# the key that opened root until now, and GitHub as "deploy" with the deploy key,
# which can start one program only. The key given here is the public half.
#
# It can be started again at any time and changes only what is not yet so.

set -euo pipefail
umask 022

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
HERE="$(cd "$(dirname "$0")" && pwd)"

REPOSITORY="${ALSHIMY_REPOSITORY:-https://github.com/Owlah2025/alshimy.git}"
ADMIN=""
DEPLOY_KEY=""
while [ $# -gt 0 ]; do
  case "$1" in
    --admin) ADMIN="${2:-}" ;;
    --deploy-key) DEPLOY_KEY="${2:-}" ;;
    *) stop 2 "unknown: $1" ;;
  esac
  shift 2 || stop 2 "$1 needs a value"
done

[ "$(id -u)" -eq 0 ] || stop 2 "has to run as root"
[[ "$ADMIN" =~ ^[a-z][a-z0-9-]{0,30}$ ]] || stop 2 "--admin needs a name in small letters"
[ "$ADMIN" != deploy ] || stop 2 "the admin cannot be called deploy"
[ -z "$DEPLOY_KEY" ] || [[ "$DEPLOY_KEY" =~ ^ssh-ed25519\ [A-Za-z0-9+/=]+(\ [A-Za-z0-9@._-]+)?$ ]] \
  || stop 2 "--deploy-key is not the public half of an ed25519 key"
# shellcheck source=/dev/null
[ "$(. /etc/os-release && echo "$ID $VERSION_ID")" = "ubuntu 24.04" ] || stop 2 "this is not Ubuntu 24.04"
# Closing root's door before somebody else has a key would lock everybody out.
[ -s "/home/$ADMIN/.ssh/authorized_keys" ] || [ -s /root/.ssh/authorized_keys ] \
  || stop 2 "root has no key in authorized_keys, so nobody could sign in afterwards"

# put FILE MODE: writes standard input there, if it is not the same already.
put() {
  local new
  new="$(mktemp)"
  cat >"$new"
  if cmp -s "$new" "$1" && [ "$(stat -c %a "$1")" = "$2" ]; then
    rm "$new"
    return 1
  fi
  install -D -o root -g root -m "$2" "$new" "$1"
  rm "$new"
  step "wrote $1"
}

# folder PATH MODE OWNER
folder() {
  if [ "$(stat -c '%a %u:%g' "$1" 2>/dev/null)" != "$2 $3" ]; then
    install -d -m "$2" -o "${3%:*}" -g "${3#*:}" "$1"
    step "folder $1"
  fi
}

# need PACKAGE…: installs what is missing.
need() {
  local package missing=()
  for package in "$@"; do
    [ "$(dpkg-query -W -f '${Status}' "$package" 2>/dev/null)" = "install ok installed" ] || missing+=("$package")
  done
  [ "${#missing[@]}" -gt 0 ] || return 0
  step "installing ${missing[*]}"
  apt-get update -qq
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "${missing[@]}" >/dev/null
}

step "programs"
need ca-certificates curl git jq openssl age rclone ufw unattended-upgrades systemd-timesyncd sudo
if [ ! -s /etc/apt/keyrings/docker.asc ]; then
  install -d -m 755 /etc/apt/keyrings
  curl -fsSL --retry 5 https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc.new
  mv /etc/apt/keyrings/docker.asc.new /etc/apt/keyrings/docker.asc
fi
put /etc/apt/sources.list.d/docker.list 644 <<LIST || true
deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu noble stable
LIST
need docker-ce docker-ce-cli containerd.io docker-compose-plugin
systemctl enable --now docker >/dev/null 2>&1

step "security updates by themselves"
put /etc/apt/apt.conf.d/20auto-upgrades 644 <<'CONF' || true
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
CONF

step "clock"
systemctl enable --now systemd-timesyncd >/dev/null 2>&1

# A container shares the memory of the machine around it: no swap of its own.
if [ ! -e /.dockerenv ] && [ ! -e /run/systemd/container ] && [ -z "$(swapon --show --noheadings)" ]; then
  step "2 GB of swap"
  fallocate -l 2G /swapfile
  chmod 600 /swapfile
  mkswap /swapfile >/dev/null
  swapon /swapfile
  grep -q '^/swapfile ' /etc/fstab || echo '/swapfile none swap sw 0 0' >>/etc/fstab
fi

step "folders"
folder "$ROOT" 755 0:0
folder "$ROOT/env" 700 0:0
folder "$ROOT/tls" 700 0:0
folder "$ROOT/caddy" 755 0:0
folder "$ROOT/releases" 755 0:0
folder "$ROOT/state" 700 0:0
folder "$ROOT/state/page" 755 0:0
folder "$ROOT/state/env-good" 700 0:0
folder "$ROOT/backups" 700 0:0
folder "$ROOT/data" 755 0:0
# The users of the two images; their containers never run as root.
folder "$ROOT/data/postgres" 700 70:70
folder "$ROOT/data/redis" 700 999:1000
if [ ! -d "$ROOT/repo/.git" ]; then
  git clone --quiet "$REPOSITORY" "$ROOT/repo"
  step "cloned the repository"
fi

step "people"
if ! id "$ADMIN" >/dev/null 2>&1; then
  adduser --quiet --disabled-password --gecos "" "$ADMIN"
  step "made the user $ADMIN"
fi
folder "/home/$ADMIN/.ssh" 700 "$(id -u "$ADMIN"):$(id -g "$ADMIN")"
if [ ! -s "/home/$ADMIN/.ssh/authorized_keys" ]; then
  install -m 600 -o "$ADMIN" -g "$ADMIN" /root/.ssh/authorized_keys "/home/$ADMIN/.ssh/authorized_keys"
  step "$ADMIN has root's key now"
fi
# The key is the only thing that opens this user, so there is no password to ask.
put "/etc/sudoers.d/alshimy-admin" 440 <<<"$ADMIN ALL=(ALL) NOPASSWD: ALL" || true

if ! id deploy >/dev/null 2>&1; then
  adduser --quiet --disabled-password --gecos "" deploy
  step "made the user deploy"
fi
# Ubuntu puts a new user into the group "users" too.
if [ "$(id -nG deploy)" != deploy ]; then
  usermod --groups "" deploy
  step "deploy is in no other group"
fi
# Its files belong to root, so that it cannot write itself another line.
folder /home/deploy 755 0:0
folder /home/deploy/.ssh 755 0:0
if [ -n "$DEPLOY_KEY" ]; then
  put /home/deploy/.ssh/authorized_keys 644 <<<"restrict,command=\"sudo /usr/local/sbin/alshimy-gate\" $DEPLOY_KEY" || true
fi
put /usr/local/sbin/alshimy-gate 755 <"$HERE/gate.sh" || true
# Without arguments, and with the one variable in which SSH hands over the words.
put /etc/sudoers.d/alshimy-deploy 440 <<'SUDO' || true
Defaults!/usr/local/sbin/alshimy-gate env_keep += "SSH_ORIGINAL_COMMAND"
deploy ALL=(root) NOPASSWD: /usr/local/sbin/alshimy-gate ""
SUDO
visudo --check --quiet || stop 3 "sudo refuses its rules; repair /etc/sudoers.d on this console before you leave it"

step "SSH with keys only"
if put /etc/ssh/sshd_config.d/00-alshimy.conf 644 <<SSHD; then
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
AllowUsers $ADMIN deploy
X11Forwarding no
SSHD
  mkdir -p /run/sshd
  sshd -t || stop 3 "SSH refuses its settings; repair /etc/ssh/sshd_config.d on this console before you leave it"
  systemctl reload-or-restart ssh
fi

step "firewall for 22 and 443"
ufw default deny incoming >/dev/null
ufw default allow outgoing >/dev/null
ufw allow 22/tcp >/dev/null
ufw allow 443/tcp >/dev/null
ufw --force enable >/dev/null

step "timers"
reload=no
for unit in "$HERE"/../systemd/*; do
  [ -f "$unit" ] || continue
  name="$(basename "$unit")"
  if put "/etc/systemd/system/$name" 644 < <(cat "$unit"); then reload=yes; fi
done
if [ "$reload" = yes ]; then systemctl daemon-reload; fi
for unit in "$HERE"/../systemd/*.timer; do
  [ -f "$unit" ] || continue
  systemctl enable --now "$(basename "$unit")" >/dev/null 2>&1
done

step "done. Before you close this window, open a second one and sign in as $ADMIN"
