#!/usr/bin/env bash
#
# world.sh — on the server of a rehearsal: starts the made-up outside world
# (world.compose.yaml), makes this machine and the site's containers believe its
# names, and signs the site's certificate as Cloudflare would.

set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
WORLD=/srv/world
ROOT=/srv/alshimy
STORE=made-up-account.r2.cloudflarestorage.com

mkdir -p "$WORLD/certs" "$WORLD/log"
cp "$HERE/world.Caddyfile" "$WORLD/Caddyfile"
jq -r 'to_entries[] | .key as $n | .value |
  "@rule\($n) {", (.AllowedOrigins[] | "\theader Origin \(.)"), "\tmethod \(.AllowedMethods | join(" "))", "}",
  "header @rule\($n) {", "\tAccess-Control-Allow-Origin {http.request.header.Origin}",
  "\tAccess-Control-Expose-Headers \"\(.ExposeHeaders | join(", "))\"", "\tVary Origin", "\tdefer", "}"' \
  "$HERE/../r2/cors-public.json" >"$WORLD/cors-public.caddy"
cd "$WORLD/certs"
if [ ! -f world.crt ]; then
  openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=made-up world" -keyout world-ca.key -out world-ca.crt \
    -addext "basicConstraints=critical,CA:TRUE" 2>/dev/null
  openssl req -newkey rsa:2048 -nodes -subj "/CN=world" -keyout world.key -out world.csr 2>/dev/null
  openssl x509 -req -days 30 -in world.csr -CA world-ca.crt -CAkey world-ca.key -out world.crt 2>/dev/null \
    -extfile <(echo "subjectAltName=DNS:alshimy.com,DNS:www.alshimy.com,DNS:$STORE,DNS:media.alshimy.com,DNS:ghcr.io,DNS:purge.alshimy.test,DNS:ping.alshimy.test,DNS:api.pwnedpasswords.com,DNS:www.googleapis.com,DNS:api.telegram.org,DNS:api.resend.com,DNS:mailbox.alshimy.test,DNS:phones.alshimy.test")
fi
openssl x509 -req -days 90 -in "$ROOT/tls/origin.csr" -CA world-ca.crt -CAkey world-ca.key -copy_extensions copy \
  -out "$ROOT/tls/origin.crt" 2>/dev/null
cp "$ROOT/tls/cloudflare.crt" "$ROOT/tls/cloudflare.key" .

cp world-ca.crt /usr/local/share/ca-certificates/world.crt
update-ca-certificates >/dev/null 2>&1
cp /etc/ssl/certs/ca-certificates.crt "$WORLD/ca-certificates.crt"
grep -q "$STORE" /etc/hosts || echo "10.88.0.10 ghcr.io $STORE media.alshimy.com purge.alshimy.test ping.alshimy.test" >>/etc/hosts
# Docker reads the authorities when it starts.
systemctl restart docker

# The address of this machine that a visitor uses. The site has 127.0.0.1.
WORLD_ADDRESS="$(ip -4 -oneline address show eth0 | sed 's|.* inet \([0-9.]*\)/.*|\1|')"
export WORLD_ADDRESS
docker compose --progress quiet --file "$HERE/world.compose.yaml" up --detach --wait
# As T066 makes them. R2 keeps no older versions of a file, so neither does this.
docker compose --file "$HERE/world.compose.yaml" exec -T storage sh -ec '
  mc alias set local http://127.0.0.1:9000 made-up-root made-up-root-password
  for bucket in alshimy-private alshimy-media alshimy-backups; do mc mb --ignore-existing "local/$bucket"; done
  mc anonymous set download local/alshimy-media
  mc admin user add local made-up-access "made-up\$secret"
  mc admin user add local made-up-backup made-up-backup-secret
  mc admin policy attach local readwrite --user made-up-access
  mc admin policy attach local readwrite --user made-up-backup' >/dev/null
echo "world: ok"
