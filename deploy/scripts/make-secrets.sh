#!/usr/bin/env bash
#
# make-secrets.sh — makes every secret that nobody has to type
# (specs/009-deployment/contracts/configuration.md).
#
#   env/generated.env   passwords of the database and of Redis, signing keys
#   tls/origin.*        the site's key, and the request that Ahmed pastes at
#                       Cloudflare; Cloudflare's answer becomes origin.crt
#   tls/edge-ca.*       our authority, the only one that Caddy believes
#   tls/cloudflare.*    its certificate for Cloudflare
#   tls/release-check.* its certificate for the scripts of this server
#   tls/redis-ca.*, tls/redis.*   the same for Redis
#   env/backup.key      the private half of the backup key; its first lines name
#                       the public half, which goes into backup.env
#
# It adds what is missing and never changes what is there, so it can be started
# again at any time. It prints names and never a value.

set -euo pipefail
umask 077

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"

GENERATED="$ROOT/env/generated.env"
TLS="$ROOT/tls"
SITE="alshimy.com"
TEN_YEARS=3650
# The user "redis" of the image; its container never runs as root.
REDIS_UID=999

for tool in openssl age-keygen; do
  command -v "$tool" >/dev/null || stop 2 "$tool is not installed; server-setup.sh installs it"
done

mkdir -p "$ROOT/env" "$TLS"
chmod 700 "$ROOT/env" "$TLS"
rm -rf "$TLS"/.new.*
WORK="$(mktemp -d "$TLS/.new.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

# add NAME VALUE: writes a whole new file and renames it, so that a power cut
# leaves the old one or the new one. A name without a value counts as missing.
add() {
  [ -z "$(env_value "$GENERATED" "$1")" ] || return 0
  {
    if [ -f "$GENERATED" ]; then grep -vE "^[[:space:]]*$1=" "$GENERATED" || true; fi
    printf '%s=%s\n' "$1" "$2"
  } >"$GENERATED.new"
  mv "$GENERATED.new" "$GENERATED"
  step "made $1"
}

# 32 random bytes in letters that need no quotes in a file or an address.
random() { openssl rand -hex 32; }

add POSTGRES_PASSWORD "$(random)"
add DATABASE_URL "postgres://alshimy:$(env_value "$GENERATED" POSTGRES_PASSWORD)@postgres:5432/alshimy?sslmode=disable"
add REDIS_PASSWORD "$(random)"
for name in SESSION_CSRF_KEY ANONYMOUS_COOKIE_SIGNING_KEY ANONYMOUS_CSRF_KEY IDENTITY_OTP_PEPPER ADMISSION_LIMITER_HMAC_KEY \
  QUESTION_KEY TELEGRAM_WEBHOOK_SECRET; do
  add "$name" "$(random)"
done
# This one is used as it stands and has to be 32 characters long
# (internal/outbox): 24 random bytes.
add OUTBOX_PROTECTED_PAYLOAD_KEY "$(openssl rand -base64 24 | tr '+/' '-_')"
add OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION v1
chmod 600 "$GENERATED"

# keep NAME: moves a finished pair to its place, the certificate last. A pair
# without a certificate is an unfinished one and is made again.
keep() {
  chmod 600 "$WORK/$1.key"
  chmod 644 "$WORK/$1.crt"
  mv "$WORK/$1.key" "$TLS/$1.key"
  mv "$WORK/$1.crt" "$TLS/$1.crt"
  step "made the certificate $1"
}

# authority NAME COMMON-NAME
authority() {
  [ ! -f "$TLS/$1.crt" ] || return 0
  openssl req -x509 -newkey rsa:2048 -nodes -sha256 -days "$TEN_YEARS" -subj "/CN=$2" \
    -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -keyout "$WORK/$1.key" -out "$WORK/$1.crt" 2>/dev/null
  keep "$1"
}

# signed NAME AUTHORITY COMMON-NAME USE [ALTERNATIVE-NAME]
signed() {
  [ ! -f "$TLS/$1.crt" ] || return 0
  {
    printf 'basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature,keyEncipherment\n'
    printf 'extendedKeyUsage=%s\n' "$4"
    if [ -n "${5:-}" ]; then printf 'subjectAltName=%s\n' "$5"; fi
  } >"$WORK/$1.ext"
  openssl req -newkey rsa:2048 -nodes -sha256 -subj "/CN=$3" -keyout "$WORK/$1.key" -out "$WORK/$1.csr" 2>/dev/null
  openssl x509 -req -sha256 -days "$TEN_YEARS" -in "$WORK/$1.csr" -extfile "$WORK/$1.ext" \
    -CA "$TLS/$2.crt" -CAkey "$TLS/$2.key" -set_serial "0x$(openssl rand -hex 16)" -out "$WORK/$1.crt" 2>/dev/null
  keep "$1"
}

authority edge-ca "alshimy edge authority"
signed cloudflare edge-ca "alshimy-cloudflare" clientAuth
# Caddy knows this name (deploy/caddy/Caddyfile, @maintenance).
signed release-check edge-ca "alshimy-release-check" clientAuth
authority redis-ca "alshimy redis authority"
signed redis redis-ca "redis" serverAuth "DNS:redis"
# Only root may give a file away; a test without root has no container either.
[ "$(id -u)" -ne 0 ] || chown "$REDIS_UID" "$TLS/redis.key"

if [ ! -f "$TLS/origin.key" ]; then
  openssl genrsa -out "$WORK/origin.key" 2048 2>/dev/null
  chmod 600 "$WORK/origin.key"
  mv "$WORK/origin.key" "$TLS/origin.key"
  step "made the site's key"
fi
if [ ! -f "$TLS/origin.csr" ]; then
  openssl req -new -sha256 -key "$TLS/origin.key" -subj "/CN=$SITE" \
    -addext "subjectAltName=DNS:$SITE,DNS:*.$SITE" -out "$WORK/origin.csr" 2>/dev/null
  chmod 644 "$WORK/origin.csr"
  mv "$WORK/origin.csr" "$TLS/origin.csr"
  step "made the request origin.csr"
fi

if [ ! -f "$ROOT/env/backup.key" ]; then
  age-keygen -o "$WORK/backup.key" 2>/dev/null
  mv "$WORK/backup.key" "$ROOT/env/backup.key"
  step "made the backup key"
fi

if [ ! -f "$TLS/origin.crt" ]; then
  step "still missing: tls/origin.crt, which Cloudflare gives for origin.csr"
fi
step "done"
