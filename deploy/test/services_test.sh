#!/usr/bin/env bash
#
# services_test.sh IMAGE — each of the five programs of the API's image starts
# with exactly the variables that deploy/compose.yaml gives it, in production
# mode ("Different for each service" in contracts/configuration.md). The
# rehearsal cannot show this: it runs as staging and sends no real email.
#
# Every value is made up, and the programs have no network.

set -euo pipefail

IMAGE="$1"
HERE="$(cd "$(dirname "$0")" && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
export ALSHIMY_ROOT="$WORK/srv" COMMIT=test
# shellcheck source=../scripts/lib.sh
. "$HERE/../scripts/lib.sh"

fail() { echo "services-test: $1" >&2; exit 1; }

"$HERE/../scripts/make-secrets.sh" >/dev/null
"$HERE/fill-env.sh" "$ALSHIMY_ROOT"
compose "$HERE/.." config --format json >"$WORK/config.json"

names() { jq -r --arg service "$1" '.services[$service].environment // {} | keys[]' "$WORK/config.json"; }
app="$(grep -oE '^[A-Z0-9_]+=' "$ALSHIMY_ROOT/env/app.env" | tr -d =)"

# has SERVICE NAME…: these names and those of app.env (for the two that read it), and no other.
has() {
  local service="$1" wanted
  shift
  wanted="$(printf '%s\n' "$@")"
  case "$service" in api | worker) wanted="$wanted"$'\n'"$app" ;; esac
  diff <(sort -u <<<"$wanted") <(names "$service" | sort) || fail "$service gets other names than it should"
}
both=(DATABASE_URL REDIS_PASSWORD SESSION_CSRF_KEY ANONYMOUS_COOKIE_SIGNING_KEY ANONYMOUS_CSRF_KEY IDENTITY_OTP_PEPPER
  ADMISSION_LIMITER_HMAC_KEY OUTBOX_PROTECTED_PAYLOAD_KEY OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION S3_ACCESS_KEY S3_SECRET_KEY
  YOUTUBE_API_KEY QUESTION_KEY TELEGRAM_WEBHOOK_SECRET SERVICE_ROLE EMAIL_ENABLED)
has api "${both[@]}" HUMAN_CHECK_SECRET_KEY
has worker "${both[@]}" EMAIL_API_KEY CLOUDFLARE_PURGE_TOKEN TELEGRAM_BOT_TOKEN
has web ALSHIMY_API_ORIGIN
has caddy SITE_LISTED HSTS_MAX_AGE
has postgres POSTGRES_USER POSTGRES_DB POSTGRES_PASSWORD
has redis REDIS_PASSWORD

value() { jq -r --arg service "$1" --arg name "$2" '.services[$service].environment[$name]' "$WORK/config.json"; }
# In the JSON a "$" is written twice, as in a Compose file.
# shellcheck disable=SC2016
[ "$(value worker S3_SECRET_KEY)" = 'made-up$$secret' ] || fail "a \$ in a value is not handed on"
addresses="$(jq -r '[.services.caddy, .services.web | .networks.inside.ipv4_address] | join(",")' "$WORK/config.json")"
[ "$(value api TRUSTED_PROXIES)" = "$addresses" ] || fail "TRUSTED_PROXIES are not the addresses of caddy and web"
[ "$(jq -r '[.services | to_entries[] | select(.value.ports) | .key] | join(",")' "$WORK/config.json")" = caddy ] \
  || fail "another service than caddy has a port"

# A film is prepared for an hour, and visitors come meanwhile.
[ "$(jq -r '[.services | to_entries[] | select(.value.cpu_shares) | "\(.key) \(.value.cpu_shares) \(.value.cpus)"] | join(",")' "$WORK/config.json")" = "worker 256 2" ] \
  || fail "the worker alone gets less of the processors"

# run SERVICE PROGRAM ARGUMENTS…
run() {
  local service="$1"
  shift
  jq -r --arg service "$service" '.services[$service].environment | to_entries[] | "\(.key)=\(.value | gsub("\\$\\$"; "$"))"' \
    "$WORK/config.json" >"$WORK/$service.env"
  docker run --rm --network none --read-only --cap-drop ALL --env-file "$WORK/$service.env" "${extra[@]}" "$IMAGE" "$@" 2>&1
}
extra=()

starts() { run "$@" >"$WORK/out" || { cat "$WORK/out" >&2; fail "$2 does not start with what $1 gets"; }; }
# These two have no way to stop after the settings. The database is the first
# thing they look for afterwards, and here there is none.
reaches_database() {
  local want="$1"
  shift
  if run "$@" >"$WORK/out"; then fail "$2 found a database"; fi
  grep -qF "$want" "$WORK/out" || { cat "$WORK/out" >&2; fail "$2 does not get past its settings"; }
}

# That this hides its keys is shown in the rehearsal, where a worker is at work.
[ "$(docker run --rm --network none "$IMAGE" stat -c %a /usr/local/bin/alshimy-worker)" = 711 ] || fail "everybody may read the worker's program"

starts api alshimy-api -check-config
starts worker alshimy-worker -check-config
starts worker alshimy-email-preflight -offline
reaches_database "opening migration source" api alshimy-migrate version
extra=(-e "BOOTSTRAP_ADMIN_PASSWORD=made-up for this test only")
reaches_database "connecting to the database" api alshimy-bootstrap-admin -email first@example.test -display-name First \
  -operation-id first-admin -principal services-test -confirm-production
extra=()

# Without a key for YouTube, and without its line, the site still starts.
[ "$(value api YOUTUBE_API_KEY)" = made-up-youtube-key ] && [ "$(value worker YOUTUBE_API_KEY)" = made-up-youtube-key ] \
  || fail "the key for YouTube is not handed on"
for change in 's/^YOUTUBE_API_KEY=.*/YOUTUBE_API_KEY=/' '/^YOUTUBE_API_KEY=/d'; do
  sed -i "$change" "$ALSHIMY_ROOT/env/providers.env"
  compose "$HERE/.." config --format json >"$WORK/config.json"
  [ -z "$(value api YOUTUBE_API_KEY)$(value worker YOUTUBE_API_KEY)" ] || fail "there is still a key for YouTube"
  starts api alshimy-api -check-config
  starts worker alshimy-worker -check-config
done

# The same for the bot of Telegram, whose token the API never gets.
[ "$(value worker TELEGRAM_BOT_TOKEN)" = 100000000:made-up-telegram-token-of-no-bot ] || fail "the token of the bot is not handed on"
sed -i "s/^TELEGRAM_BOT_TOKEN=.*/TELEGRAM_BOT_TOKEN='made-up-but-no-token'/" "$ALSHIMY_ROOT/env/providers.env"
compose "$HERE/.." config --format json >"$WORK/config.json"
if run worker alshimy-worker -check-config >"$WORK/out"; then fail "the worker starts with something that is no token"; fi
grep -q TELEGRAM_BOT_TOKEN "$WORK/out" || fail "the worker does not name the token that is wrong"
if grep -q made-up-but-no-token "$WORK/out"; then fail "the worker shows what stands in the place of the token"; fi
for change in 's/^TELEGRAM_BOT_TOKEN=.*/TELEGRAM_BOT_TOKEN=/' '/^TELEGRAM_BOT_TOKEN=/d'; do
  sed -i "$change" "$ALSHIMY_ROOT/env/providers.env"
  compose "$HERE/.." config --format json >"$WORK/config.json"
  [ -z "$(value worker TELEGRAM_BOT_TOKEN)" ] || fail "there is still a token for Telegram"
  starts worker alshimy-worker -check-config
done

# The other way round: the test would notice a service that got too little.
sed -i '/^HUMAN_CHECK_SITE_KEY=/d' "$ALSHIMY_ROOT/env/app.env"
compose "$HERE/.." config --format json >"$WORK/config.json"
if run api alshimy-api -check-config >"$WORK/out"; then fail "the API starts without its site key"; fi
grep -q HUMAN_CHECK_SITE_KEY "$WORK/out" || fail "the API does not name what is missing"

echo "services-test: ok"
