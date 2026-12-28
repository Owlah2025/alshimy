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
# Another run of the check ends in the middle of this one, as the timer's may.
pretend docker "if [ \"\$1\" = inspect ] && [[ \"\$3\" == *RestartCount* ]]; then rm -f $STATE/restarts.new; touch $STATE/restarts; fi; exec $real \"\$@\""
rm -f "$STATE/restarts"
only fine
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

# A recording that a question does not show any more, and that visitors can still open.
row files-not-cleared "INSERT INTO public_voice_copies (key, released_at) VALUES ('answers/$(printf '0%.0s' {1..32})/answer.mp3', now() - interval '61 minutes')" \
  "DELETE FROM public_voice_copies WHERE key LIKE 'answers/000000000000%'"

# sending CHANNEL STATUS REASON MINUTES: one that was due, or that ended, so long ago.
sending() {
  echo "INSERT INTO answer_deliveries (question_id, revision, channel, status, reason, next_attempt_at, created_at)
    VALUES ('$event', 1, '$1', '$2', NULLIF('$3', ''), now() - interval '$4 minutes', now() - interval '$4 minutes');"
}
no_answers="DELETE FROM answer_deliveries WHERE question_id = '$event'"
row answers-failed "$(sending email failed email_refused 1)" "$no_answers"
row answers-waiting "$(sending email waiting "" 16)" "$no_answers"
# A worker that stopped in the middle of it, and nobody went on.
row answers-waiting "INSERT INTO answer_deliveries (question_id, revision, channel, status, claim, claimed_until)
  VALUES ('$event', 1, 'telegram', 'sending', '$event', now() - interval '16 minutes')" "$no_answers"
# An older fault, an answer that Telegram did not take and that goes by email, and
# one that waits for the next day.
row fine "$(sending email failed email_refused 61)" "$no_answers"
row fine "$(sending telegram failed chat_gone 2) $(sending email waiting "" 1)" "$no_answers"
row fine "$(sending email waiting daily_limit 600)" "$no_answers"

# attempt_of MINUTES: one that should have ended so long ago. result STATUS MINUTES: the message about one.
attempt_of() {
  echo "INSERT INTO exam_attempts (id, exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order)
    VALUES ('$event', '$event', '$event', '$event', now() - interval '1 hour', now() - interval '$1 minutes', 60, '[]')"
}
result() {
  local held="NULL, NULL"
  if [ "$1" = sending ]; then held="'$event', now() - interval '$2 minutes'"; fi
  echo "INSERT INTO exam_notices (attempt_id, release, status, next_attempt_at, claim, claimed_until)
    VALUES ('$event', 1, '$1', now() - interval '$2 minutes', $held)"
}
no_attempt="DELETE FROM exam_attempts WHERE id = '$event'"
no_result="DELETE FROM exam_notices WHERE attempt_id = '$event'"
row attempts-not-submitted "$(attempt_of 3)" "$no_attempt"
row fine "$(attempt_of 1)" "$no_attempt"
row results-waiting "$(result waiting 16)" "$no_result"
row results-waiting "$(result sending 16)" "$no_result"
row fine "$(result waiting 14)" "$no_result"
# used_up ROLE MINUTES: somebody tried all codes for the new password of this account.
used_up() {
  echo "INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at)
      VALUES ('$event', 'rehearsal@example.test', 'rehearsal@example.test', '$1', 'ACTIVE', 'rehearsal', now());
    INSERT INTO identity_security_events (event_type, account_id, request_id, occurred_at)
      VALUES ('PASSWORD_RESET_CODE_EXHAUSTED', '$event', 'rehearsal', now() - interval '$2 minutes')"
}
nobody="DELETE FROM identity_security_events WHERE account_id = '$event'; DELETE FROM accounts WHERE id = '$event'"
row reset-codes-used-up "$(used_up ADMIN 1)" "$nobody"
row fine "$(used_up ADMIN 61)" "$nobody"
# The dashboard says nothing of students either: anybody can do this to anybody.
row fine "$(used_up STUDENT 1)" "$nobody"

# bot NAME CHANGE: what the worker wrote down about the bot, and the check says NAME.
bot() {
  row "$1" "CREATE TABLE rehearsal_bot AS SELECT * FROM service_checks WHERE name = 'telegram'; $2" \
    "DELETE FROM service_checks WHERE name = 'telegram'; INSERT INTO service_checks SELECT * FROM rehearsal_bot; DROP TABLE rehearsal_bot"
}
silent() { echo "UPDATE service_checks SET ok = false, detail = detail || jsonb_build_object('error', 'network', 'since', now() - interval '$1 minutes') WHERE name = 'telegram'"; }
gone="DELETE FROM service_checks WHERE name = 'telegram'"
bot telegram-bot "$(silent 16)"
bot telegram-bot "$gone"
bot telegram-bot "UPDATE service_checks SET checked_at = now() - interval '121 minutes' WHERE name = 'telegram'"
bot fine "$(silent 5)"
# Without a token there is no bot to look after.
cp -p "$ROOT/env/providers.env" "$FAKE/providers.env"
sed -i '/^TELEGRAM_BOT_TOKEN=/d' "$ROOT/env/providers.env"
bot fine "$gone"
cp -p "$FAKE/providers.env" "$ROOT/env/providers.env"

# films STATE WHAT_ELSE: two films that arrived three days ago.
films() {
  local id
  for id in 1 2; do
    id="${event%?}$id"
    echo "INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ('$id', 'VIDEO', '$event', 'PUBLIC');
      INSERT INTO media_asset_versions (id, logical_asset_id, kind, storage_object_key, storage_object_version, content_type, size_bytes, state)
        VALUES ('$id', '$id', 'VIDEO', 'rehearsal/$id', 'rehearsal', 'video/mp4', 1, '$1');
      INSERT INTO upload_intents (asset_version_id, expected_object_key, expected_content_type, expected_size_bytes, max_size_bytes, created_at, expires_at, completed_at, completion_fingerprint)
        VALUES ('$id', 'rehearsal/$id', 'video/mp4', 1, 1, now() - interval '3 days', now() - interval '2 days', now() - interval '3 days', 'rehearsal');"
  done
  echo "$2"
}
# claim HOURS, attempt HOURS: a try that began, and one that failed, so long ago.
claim() {
  echo "UPDATE media_asset_versions SET state = 'PROCESSING', processing_attempt_count = $2, active_processing_attempt_kind = 'FULL', work_claim_token = 'rehearsal',
    processing_attempt_token = 'rehearsal', processing_stage = 'TRANSCODING', processing_progress_percent = 1, processing_updated_at = now(),
    work_claimed_at = now() - interval '$1 hours', work_lease_expires_at = now() + interval '1 hour' WHERE id = '$event';"
}
attempt() { echo "INSERT INTO processing_attempts (asset_version_id, operation_id, state, error_reason, completed_at) VALUES ('$event', 'rehearsal-$1', 'FAILED', 'rehearsal', now() - interval '$1 hours');"; }
no_films="DELETE FROM processing_attempts WHERE operation_id LIKE 'rehearsal-%'; DELETE FROM outbox_events WHERE correlation_id = 'admin-retry';
  DELETE FROM upload_intents WHERE completion_fingerprint = 'rehearsal'; DELETE FROM media_asset_versions WHERE storage_object_version = 'rehearsal';
  DELETE FROM media_assets WHERE owner_account_id = '$event'"
one="DELETE FROM media_asset_versions WHERE storage_object_version = 'rehearsal' AND id <> '$event';"
retried="INSERT INTO outbox_events (id, event_type, schema_version, source_module, aggregate_type, aggregate_id, aggregate_revision, safe_payload, occurred_at, available_at, correlation_id)
  VALUES ('$event', 'media.rehearsal', 1, 'MEDIA_AND_ASSETS', 'MEDIA', '$event', 1, '{}', now(), now(), 'admin-retry');"
# The part "film" of the rehearsal has prepared a film today, and on a day with a
# film at work the others may wait. So for these faults it was two days ago.
prepared() {
  sql alshimy "SET session_replication_role = replica;
    UPDATE processing_attempts SET completed_at = completed_at $1 interval '2 days';
    UPDATE media_asset_versions SET work_claimed_at = work_claimed_at $1 interval '2 days' WHERE work_claimed_at IS NOT NULL"
}
prepared -
row films-waiting "$(films VALIDATED "")" "$no_films"
row films-waiting "$(films VALIDATED "$(attempt 25)")" "$no_films"
row film-stuck "$(films VALIDATED "$one $(claim 25 1)")" "$no_films"
row film-stuck "$(films VALIDATED "$one $(claim 1 2) $(attempt 25)")" "$no_films"
# A long row that moves, also one that begins to: one film is at work, one ended,
# or an admin has just said that it shall be tried again.
row fine "$(films VALIDATED "$(claim 11 1)")" "$no_films"
row fine "$(films VALIDATED "$(attempt 2)")" "$no_films"
row fine "$(films VALIDATED "$one $retried")" "$no_films"
# A film whose first three tries failed long ago, and that is tried again now.
row fine "$(films VALIDATED "$one $(claim 1 1) $(attempt 70) $(attempt 60) $(attempt 50)")" "$no_films"
# Films that are ready and wait for an admin's yes, and films that failed.
row fine "$(films READY "UPDATE media_asset_versions SET public_key = 'media/' || id || '/hls/' || repeat('a', 24) || '/master.m3u8' WHERE storage_object_version = 'rehearsal';")" "$no_films"
row fine "$(films PROCESS_FAILED "")" "$no_films"
# A film that nobody wants any more, on its way and ready.
row files-not-cleared "$(films PROCESS_FAILED "UPDATE media_assets SET retired_at = now() - interval '7 hours' WHERE id = '$event';")" "$no_films"
row files-not-cleared "$(films READY "UPDATE media_assets SET retired_at = now() - interval '31 days' WHERE id = '$event';")" "$no_films"
row fine "$(films READY "UPDATE media_assets SET retired_at = now() - interval '7 hours' WHERE id = '$event';")" "$no_films"
prepared +

# A published lesson with a film, and a storage that answers with these headers.
lesson="$(films READY "$one UPDATE media_asset_versions SET public_key = 'media/' || id || '/hls/' || repeat('a', 24) || '/master.m3u8' WHERE id = '$event';
  INSERT INTO items (id, item_type_id, category_id, title, slug, recorded_at, video_source, video_asset_id, state, published_at)
    VALUES ('$event', '$event', '$event', 'rehearsal', 'rehearsal-film', current_date, 'r2', '$event', 'published', now());")"
no_lesson="DELETE FROM items WHERE id = '$event'; $no_films"
media() {
  printf 'HTTP/2 %s\r\n%s\r\n\r\n' "${2:-200}" "$1" >"$FAKE/answer"
  pretend curl "case \"\$*\" in *media.alshimy.com*) cat '$FAKE/answer' ;; *) exec $(command -v curl) \"\$@\" ;; esac"
}
media "content-type: application/vnd.apple.mpegurl"
row media-rules "$lesson" "$no_lesson"
honest curl
media "access-control-allow-origin: https://another.example"
row media-rules "$lesson" "$no_lesson"
honest curl
media "access-control-allow-origin: https://alshimy.com"
row fine "$lesson" "$no_lesson"
honest curl
# A storage without the film, with a fault, or behind a rule that refuses or sends on,
# says nothing about its rules, but the film does not play. One that does not answer at all may be a fault of this line.
for status in 302 403 404 503; do
  media "content-type: text/plain" "$status"
  row media-storage "$lesson" "$no_lesson"
  honest curl
done
pretend curl "case \"\$*\" in *media.alshimy.com*) exit 6 ;; *) exec $(command -v curl) \"\$@\" ;; esac"
row fine "$lesson" "$no_lesson"
honest curl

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
