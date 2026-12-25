#!/usr/bin/env bash
#
# make-secrets_test.sh — what deploy/scripts/make-secrets.sh promises: names only
# in its output, files for root only, a second run that changes nothing, and
# certificates that do what each is for.

set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")/../scripts" && pwd)/make-secrets.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
export ALSHIMY_ROOT="$WORK/srv"
ENV="$ALSHIMY_ROOT/env/generated.env"
TLS="$ALSHIMY_ROOT/tls"

fail() { echo "make-secrets-test: $1" >&2; exit 1; }
sums() { (cd "$ALSHIMY_ROOT" && find . -type f -exec sha256sum {} + | sort -k 2); }

output="$("$SCRIPT" 2>&1)"

# Every name of the example has a value, and there is no other name.
diff <(grep -oE '^[A-Z0-9_]+=' "$(dirname "$SCRIPT")/../env/generated.env.example" | sort) \
  <(grep -oE '^[A-Z0-9_]+=.' "$ENV" | sed 's/.$//' | sort) || fail "the names differ from the example"

while IFS='=' read -r name value; do
  if [ "$name" != OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION ] && grep -qF -- "$value" <<<"$output"; then fail "the output shows $name"; fi
done <"$ENV"
if grep -qE 'PRIVATE KEY|AGE-SECRET' <<<"$output"; then fail "the output shows a key"; fi

[ "$(grep -cE '^(SESSION|ANONYMOUS|IDENTITY|ADMISSION|OUTBOX_PROTECTED_PAYLOAD_KEY=|POSTGRES|REDIS|QUESTION|TELEGRAM)' "$ENV")" \
  = "$(grep -E '^(SESSION|ANONYMOUS|IDENTITY|ADMISSION|OUTBOX_PROTECTED_PAYLOAD_KEY=|POSTGRES|REDIS|QUESTION|TELEGRAM)' "$ENV" | cut -d= -f2- | sort -u | wc -l)" ] \
  || fail "two names have one value"
key="$(sed -n 's/^OUTBOX_PROTECTED_PAYLOAD_KEY=//p' "$ENV")"
[ "${#key}" -eq 32 ] || fail "the outbox key is not 32 characters long"

for folder in env tls; do [ "$(stat -c %a "$ALSHIMY_ROOT/$folder")" = 700 ] || fail "$folder is open to others"; done
while IFS= read -r file; do
  [ "$(stat -c %a "$file")" = 600 ] || fail "$(basename "$file") is not 0600"
done < <(find "$ALSHIMY_ROOT" -name '*.key' -o -name '*.env')

grep -q '^# public key: age1' "$ALSHIMY_ROOT/env/backup.key" || fail "the backup key does not name its public half"

before="$(sums)"
second="$("$SCRIPT")"
[ "$before" = "$(sums)" ] || fail "a second run changed something"
if grep -q ' made ' <<<"$second"; then fail "a second run says that it made something"; fi

# One value is missing and one name is empty: only these two are made.
cp "$ENV" "$WORK/old"
sed -i -e '/^IDENTITY_OTP_PEPPER=/d' -e 's/^SESSION_CSRF_KEY=.*/SESSION_CSRF_KEY=/' "$ENV"
[ "$("$SCRIPT" | grep -c ' made ')" -eq 2 ] || fail "not exactly the two missing values were made"
diff <(grep -vE '^(IDENTITY_OTP_PEPPER|SESSION_CSRF_KEY)=' "$WORK/old" | sort) \
  <(grep -vE '^(IDENTITY_OTP_PEPPER|SESSION_CSRF_KEY)=' "$ENV" | sort) >/dev/null || fail "another value changed"
[ "$(grep -cE '^(IDENTITY_OTP_PEPPER|SESSION_CSRF_KEY)=.{64}$' "$ENV")" -eq 2 ] || fail "a missing value was not made"

# A server from before spec 006 gets the two keys of that release, and keeps the rest.
cp "$ENV" "$WORK/old"
sed -i -E '/^(QUESTION_KEY|TELEGRAM_WEBHOOK_SECRET)=/d' "$ENV"
before="$(sums | grep -v generated.env)"
[ "$("$SCRIPT" | grep -c ' made ')" -eq 2 ] || fail "not exactly the two new keys were made"
[ "$before" = "$(sums | grep -v generated.env)" ] || fail "a new key changed another file"
diff <(grep -vE '^(QUESTION_KEY|TELEGRAM_WEBHOOK_SECRET)=' "$WORK/old") \
  <(grep -vE '^(QUESTION_KEY|TELEGRAM_WEBHOOK_SECRET)=' "$ENV") >/dev/null || fail "a new key changed another value"
[ "$(grep -cE '^(QUESTION_KEY|TELEGRAM_WEBHOOK_SECRET)=[0-9a-f]{64}$' "$ENV")" -eq 2 ] || fail "a new key has another form"

verify() { openssl verify -CAfile "$TLS/$1.crt" -purpose "$2" "$TLS/$3.crt" >/dev/null 2>&1; }
verify edge-ca sslclient cloudflare || fail "Cloudflare's certificate is not good for a client"
verify edge-ca sslclient release-check || fail "the certificate of the release checks is not good for a client"
if verify edge-ca sslserver cloudflare; then fail "Cloudflare's certificate could be a server"; fi
verify redis-ca sslserver redis || fail "Redis' certificate is not good for a server"
if verify redis-ca sslclient cloudflare; then fail "one authority accepts the other's certificate"; fi
[ "$(openssl x509 -in "$TLS/release-check.crt" -noout -subject -nameopt RFC2253)" = "subject=CN=alshimy-release-check" ] \
  || fail "the name that Caddy looks for is another one"
openssl x509 -in "$TLS/redis.crt" -noout -checkhost redis | grep -q 'does match' || fail "Redis' certificate has another name"
for name in edge-ca cloudflare release-check redis-ca redis; do
  openssl x509 -in "$TLS/$name.crt" -noout -checkend $((3600 * 24 * 3640)) >/dev/null || fail "$name ends within ten years"
done
openssl req -in "$TLS/origin.csr" -noout -verify >/dev/null 2>&1 || fail "the request for the site's certificate is not whole"
openssl req -in "$TLS/origin.csr" -noout -text | grep -q 'DNS:alshimy.com, DNS:\*.alshimy.com' || fail "the request has other names"

echo "make-secrets-test: ok"
