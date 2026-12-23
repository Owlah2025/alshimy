#!/usr/bin/env bash
#
# faults.sh — on the server of a rehearsal with a running site: causes each fault
# of host-check.sh once and looks that it is named, and nothing else (T047). It
# puts everything back.

set -euo pipefail

# shellcheck source=../scripts/lib.sh
. /srv/alshimy/releases/current/scripts/lib.sh
CHECK=/srv/alshimy/releases/current/scripts/host-check.sh
FAKE="$(mktemp -d)"
tried=0
fail() { echo "faults: $1" >&2; exit 1; }

# only NAME: the check finds this problem and no other.
only() {
  tried=$((tried + 1))
  PATH="$FAKE:$PATH" "$CHECK" >/tmp/found 2>&1 || { cat /tmp/found >&2; fail "the check ended with an error at \"$1\""; }
  if [ "$1" = fine ]; then
    grep -qx "host-check: fine" /tmp/found || { cat /tmp/found >&2; fail "a server without a fault is not fine"; }
    return
  fi
  if grep -qv "^$1: " /tmp/found || ! grep -q "^$1: " /tmp/found; then
    cat /tmp/found >&2
    fail "instead of \"$1\" alone the check says this"
  fi
  sed 's/^/  /' /tmp/found
}
# pretend PROGRAM LINES: another answer of one program of the server.
pretend() { printf '#!/bin/bash\n%s\n' "$2" >"$FAKE/$1" && chmod 755 "$FAKE/$1"; }
honest() { rm -f "$FAKE/$1"; }

# The disk of the machine that rehearses is not the server's.
enough='printf "Use%% Avail\n50%% 40G\n"'
pretend df "$enough"
only fine

pretend df 'printf "Use%% Avail\n81%% 40G\n"'
only disk
pretend df 'printf "Use%% Avail\n50%% 9G\n"'
only disk
pretend df "$enough"

for service in worker web; do
  docker stop "$(container "$service")" >/dev/null
  only "service $service"
  docker start "$(container "$service")" >/dev/null
done
# Its restarts, as Docker would count them.
id="$(container web)"
real="$(command -v docker)"
"$real" inspect "$id" >/dev/null
until [ "$(docker inspect --format '{{.State.Health.Status}}' "$(container web)")$(docker inspect --format '{{.State.Health.Status}}' "$(container worker)")" = healthyhealthy ]; do sleep 1; done
only fine
pretend docker "if [ \"\$1\" = inspect ] && [ \"\${@: -1}\" = $id ] && [[ \"\$3\" == *RestartCount* ]]; then echo running healthy 4; else exec $real \"\$@\"; fi"
only "service web"
honest docker
rm -f "$STATE/restarts"

cp -p "$STATE/last-backup.json" "$FAKE/last-backup.json"
jq --arg time "$(date -u -d '27 hours ago' +%Y-%m-%dT%H:%M:%SZ)" '.finished_at = $time' "$FAKE/last-backup.json" >"$STATE/last-backup.json"
only backup
rm "$STATE/last-backup.json"
only backup
cp -p "$FAKE/last-backup.json" "$STATE/last-backup.json"

# While the worker is held it cannot take these rows away. Its health is asked
# every few seconds only, so for this short time it still counts as well.
row() {
  docker kill --signal STOP "$(container worker)" >/dev/null
  sql alshimy "SET session_replication_role = replica; $2"
  only "$1"
  sql alshimy "SET session_replication_role = replica; $3"
  docker kill --signal CONT "$(container worker)" >/dev/null
}
event=00000000-0000-4000-8000-000000000001
mail="INSERT INTO transactional_email_deliveries (event_id, template_contract, locale, provider, status, terminal_at, next_attempt_at) VALUES ('$event', 'rehearsal', 'ar', 'resend'"
row email-failed "$mail, 'EXHAUSTED', now(), now())" "DELETE FROM transactional_email_deliveries WHERE event_id = '$event'"
row email-waiting "$mail, 'QUEUED', NULL, now() - interval '16 minutes')" "DELETE FROM transactional_email_deliveries WHERE event_id = '$event'"
row media-waiting "INSERT INTO outbox_events (id, event_type, schema_version, source_module, aggregate_type, aggregate_id, aggregate_revision, safe_payload, occurred_at, available_at, correlation_id)
  VALUES ('$event', 'media.rehearsal', 1, 'MEDIA_AND_ASSETS', 'MEDIA', '$event', 1, '{}', now() - interval '16 minutes', now() - interval '16 minutes', 'rehearsal')" \
  "DELETE FROM outbox_events WHERE id = '$event'"
row files-not-cleared "INSERT INTO media_assets (id, kind, owner_account_id, visibility, retired_at) VALUES ('$event', 'AUDIO', '$event', 'PUBLIC', now() - interval '31 days')" \
  "DELETE FROM media_assets WHERE id = '$event'"

# channel NAME, playlist NAME: YouTube has not answered for too long, and the check says NAME.
channel() { row "$1" "UPDATE youtube_live SET failed_at = now() - interval '31 minutes', problem = 'unavailable'" "UPDATE youtube_live SET failed_at = NULL, problem = NULL"; }
playlist() {
  row "$1" "INSERT INTO series (id, title, slug, category_id, youtube_playlist_id, sync_enabled, created_at)
    VALUES ('$event', 'rehearsal', 'rehearsal-fault', '$event', 'PLrehearsalfault', true, now() - interval '25 hours')" "DELETE FROM series WHERE id = '$event'"
}
channel youtube-live
playlist youtube-sync
# Without a key nobody expects YouTube to answer.
cp -p "$ROOT/env/providers.env" "$FAKE/providers.env"
sed -i '/^YOUTUBE_API_KEY=/d' "$ROOT/env/providers.env"
channel fine
playlist fine
cp -p "$FAKE/providers.env" "$ROOT/env/providers.env"

pretend curl "case \"\$*\" in *cdn-cgi/trace*) echo \"Date: \$(date -u -R -d '5 minutes ago')\" ;; *) exec $(command -v curl) \"\$@\" ;; esac"
only clock
honest curl

echo '{"commit":"rehearsal","pid":"999999","step":"backup","started_at":"'"$(now)"'"}' >"$RELEASE"
only release-stopped
rm "$RELEASE"
touch -d '31 minutes ago' "$PAGE"
only release-stopped
rm "$PAGE"

for name in origin cloudflare release-check redis edge-ca redis-ca; do
  cp -p "$ROOT/tls/$name.crt" "$FAKE/$name.crt"
  openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=rehearsal" -keyout /dev/null -out "$FAKE/short.crt" 2>/dev/null
  cat "$FAKE/short.crt" >"$ROOT/tls/$name.crt"
  only "certificate $name"
  cat "$FAKE/$name.crt" >"$ROOT/tls/$name.crt"
done

# The words reach the monitor.
only fine
grep -q 'ping.alshimy.test.*"/host/fail"' /srv/world/log/world.log || fail "the monitor was not told"
# T049: what the outside monitor reads.
docker stop "$(container postgres)" >/dev/null
answer="$(curl -s --max-time 25 --write-out ' %{http_code}' --resolve alshimy.com:443:127.0.0.1 --cacert "$ROOT/tls/origin.crt" --cert "$ROOT/tls/cloudflare.crt" --key "$ROOT/tls/cloudflare.key" https://alshimy.com/api/health)"
docker start "$(container postgres)" >/dev/null
echo "  $answer"
[[ "$answer" == *'"failed"'*' 503' ]] || fail "/api/health does not say that the database is away"
if grep -qiE 'postgres:|5432|dial|refused|sqlstate|panic|10\.87' <<<"$answer"; then fail "/api/health tells a stranger too much"; fi
until [ "$(docker inspect --format '{{.State.Health.Status}}' "$(container postgres)")$(docker inspect --format '{{.State.Health.Status}}' "$(container api)")" = healthyhealthy ]; do sleep 1; done
rm -rf "$FAKE"
echo "faults: ok, $tried looks"
