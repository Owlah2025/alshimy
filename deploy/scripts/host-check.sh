#!/usr/bin/env bash
#
# host-check.sh — every 15 minutes: looks at everything that a visitor would not
# see in time, and tells the monitor "fine", or "failed" with one line for each
# problem (specs/009-deployment/contracts/operations.md). It changes nothing on
# the site. Ends with 0 when it could look, whatever it found.

set -euo pipefail
umask 077

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
[ $# -eq 0 ] || stop 2 "takes no arguments"

RESTARTS="$STATE/restarts"
problems=()
problem() { problems+=("$1"); }
seconds_since() { echo $(($(date +%s) - $(date -d "$1" +%s))); }

# disk
read -r used free < <(df --output=pcent,avail --block-size=G "$ROOT" | tail -n 1 | tr -d '%G')
if [ "$used" -gt 80 ] || [ "$free" -lt 10 ]; then problem "disk: $used% used, $free GB free"; fi

# service: Docker counts a container's restarts since it was made. The numbers of
# the last hour are kept here to see how many are new.
time="$(date +%s)"
touch "$RESTARTS"
# A file of its own for each run: the timer's may begin while somebody runs one by hand.
fresh="$(mktemp "$RESTARTS.XXXXXX")"
trap 'rm -f "$fresh"' EXIT
awk -v from=$((time - 3600)) '$1 >= from' "$RESTARTS" >"$fresh"
for service in postgres redis api worker web caddy; do
  id="$(container "$service")"
  if [ -z "$id" ]; then
    problem "service $service: is not there"
    continue
  fi
  read -r state health count < <(docker inspect --format '{{.State.Status}} {{.State.Health.Status}} {{.RestartCount}}' "$id")
  before="$(awk -v id="$id" '$2 == id { print $3; exit }' "$fresh")"
  echo "$time $id $count" >>"$fresh"
  if [ "$state" != running ]; then
    problem "service $service: $state"
  elif [ "$health" != healthy ]; then
    # A start, a release or a restart is not a fault yet.
    age="$(seconds_since "$(docker inspect --format '{{.State.StartedAt}}' "$id")")"
    if [ "$health" != starting ] || [ "$age" -gt 300 ]; then problem "service $service: $health"; fi
  elif [ $((count - ${before:-$count})) -gt 3 ]; then
    problem "service $service: restarted $((count - before)) times in an hour"
  fi
done
mv "$fresh" "$RESTARTS"

# backup
finished="$(jq -r '.finished_at // empty' "$STATE/last-backup.json" 2>/dev/null || true)"
if [ -z "$finished" ]; then
  problem "backup: there is none"
elif [ "$(seconds_since "$finished")" -gt $((26 * 3600)) ]; then
  problem "backup: the last one is of $finished"
fi

# waiting NAME QUERY: the queries of data-model.md. A database that does not
# answer is a "service" already.
waiting() {
  local count
  count="$(sql alshimy "$2" 2>/dev/null)" || return 0
  [ "$count" = 0 ] || problem "$1: $count"
}
waiting email-failed "SELECT count(*) FROM transactional_email_deliveries
  WHERE status IN ('EXHAUSTED', 'PERMANENT_FAILED') AND terminal_at > now() - interval '1 hour'"
waiting email-waiting "SELECT count(*) FROM transactional_email_deliveries
  WHERE status = 'QUEUED' AND next_attempt_at < now() - interval '15 minutes'"
waiting media-waiting "SELECT count(*) FROM outbox_events e WHERE e.source_module = 'MEDIA_AND_ASSETS'
  AND e.available_at < now() - interval '15 minutes' AND NOT EXISTS (SELECT 1 FROM media_outbox_dispatches d WHERE d.event_id = e.id)"
# Films (005, FR-043). One that is prepared for more than a day, counted from the
# end of its first try when there was one: a single try ends after 12 hours.
waiting film-stuck "SELECT count(*) FROM media_asset_versions v JOIN media_assets a ON a.id = v.logical_asset_id
  WHERE v.kind = 'VIDEO' AND v.state = 'PROCESSING' AND a.retired_at IS NULL
    AND LEAST(v.work_claimed_at, (SELECT min(completed_at) FROM (SELECT completed_at FROM processing_attempts
      WHERE asset_version_id = v.id ORDER BY completed_at DESC LIMIT GREATEST(v.processing_attempt_count - 1, 0)) tries)) < now() - interval '24 hours'"
# Films that wait for a day in which none was begun and none ended. A long row
# that moves is no fault, and neither is a film that waits for an admin's yes.
waiting films-waiting "SELECT count(*) FROM media_asset_versions v JOIN media_assets a ON a.id = v.logical_asset_id
    JOIN upload_intents u ON u.asset_version_id = v.id
  WHERE v.kind = 'VIDEO' AND v.state = 'VALIDATED' AND a.retired_at IS NULL AND u.completed_at < now() - interval '24 hours'
    AND NOT EXISTS (SELECT 1 FROM outbox_events WHERE aggregate_id = v.id AND correlation_id = 'admin-retry' AND occurred_at > now() - interval '24 hours')
    AND NOT EXISTS (SELECT 1 FROM media_asset_versions WHERE kind = 'VIDEO' AND work_claimed_at > now() - interval '24 hours')
    AND NOT EXISTS (SELECT 1 FROM processing_attempts WHERE completed_at > now() - interval '24 hours')"
# A film that never became ready goes within the hour, everything else after 30 days,
# also recorded answers. A recording that is public no more goes within minutes (006).
waiting files-not-cleared "SELECT (SELECT count(*) FROM media_assets a WHERE a.files_deleted_at IS NULL AND (
  a.retired_at < now() - interval '30 days 6 hours' OR (a.kind = 'VIDEO' AND a.retired_at < now() - interval '6 hours'
    AND NOT EXISTS (SELECT 1 FROM media_asset_versions v WHERE v.logical_asset_id = a.id AND v.state = 'READY'))))
  + (SELECT count(*) FROM public_voice_copies WHERE released_at < now() - interval '1 hour')"

# Answers to questions (006, FR-044). What Telegram did not take goes out again by
# email, so only the last sending of an answer counts.
waiting answers-failed "SELECT count(*) FROM answer_deliveries d WHERE status = 'failed' AND next_attempt_at > now() - interval '1 hour'
  AND NOT EXISTS (SELECT 1 FROM answer_deliveries later WHERE later.question_id = d.question_id AND later.status <> 'cancelled'
    AND (later.created_at, later.id) > (d.created_at, d.id))"
# An answer that waits for the next day of the emails is no fault.
waiting answers-waiting "SELECT count(*) FROM answer_deliveries
  WHERE (status = 'waiting' AND next_attempt_at < now() - interval '15 minutes' AND reason IS DISTINCT FROM 'daily_limit')
    OR (status = 'sending' AND claimed_until < now() - interval '15 minutes')"
# Exams (007). The worker submits an attempt at its end, so one that still runs two
# minutes later belongs to a student who waits for a result that nobody counts.
waiting attempts-not-submitted "SELECT count(*) FROM exam_attempts
  WHERE status = 'in_progress' AND deadline_at < now() - interval '2 minutes'"
# A result for Telegram that did not go out. It stands on the site all the same.
waiting results-waiting "SELECT count(*) FROM exam_notices
  WHERE (status = 'waiting' AND next_attempt_at < now() - interval '15 minutes')
    OR (status = 'sending' AND claimed_until < now() - interval '15 minutes')"
# Somebody tried codes for the new password of an admin until none was left.
waiting reset-codes-used-up "SELECT count(*) FROM identity_security_events e JOIN accounts a ON a.id = e.account_id
  WHERE a.role = 'ADMIN' AND e.event_type = 'PASSWORD_RESET_CODE_EXHAUSTED' AND e.occurred_at > now() - interval '1 hour'"
# The bot, only with a token. The worker looks every hour, and every five minutes
# during a fault. Answers go out by email until it works again.
if [ -n "$(env_value "$ROOT/env/providers.env" TELEGRAM_BOT_TOKEN)" ]; then
  waiting telegram-bot "SELECT count(*) FROM (SELECT) bot WHERE NOT EXISTS (SELECT 1 FROM service_checks
    WHERE name = 'telegram' AND checked_at > now() - interval '2 hours'
      AND (ok OR COALESCE((detail->>'since')::timestamptz, checked_at) > now() - interval '15 minutes'))"
fi

# The rule for other sites on the public storage (005, FR-042): without it a film
# plays on an iPhone and nowhere else. One published film is enough to ask. While
# there is none, there is nothing to look at. Only an answer with the film (200)
# says something about the rule: during a fault of the storage the advice to clear
# all copies would throw away what Cloudflare still has. Every other answer has a
# name of its own, because the film does not play: it is gone, the storage fails, or
# something in front of it refuses. No answer at all may lie in this server.
film="$(sql alshimy "SELECT v.public_key FROM items i JOIN media_asset_versions v ON v.id = i.video_asset_id
  LEFT JOIN series s ON s.id = i.series_id WHERE i.state = 'published' AND i.deleted_at IS NULL
    AND (s.id IS NULL OR (s.state = 'published' AND s.deleted_at IS NULL)) ORDER BY v.id LIMIT 1" 2>/dev/null)" || film=""
if [ -n "$film" ]; then
  site="$(env_value "$ROOT/env/app.env" PUBLIC_ORIGIN)"
  answer="$(curl --silent --head --max-time 10 --header "Origin: $site" "$(env_value "$ROOT/env/app.env" PUBLIC_MEDIA_BASE_URL)/$film" | tr -d '\r')" || answer=""
  status="$(sed -nE '1s|^HTTP/[0-9.]+ ([0-9]{3}).*|\1|p' <<<"$answer")"
  case "$status" in
    200)
      if ! grep -qixF -e "access-control-allow-origin: $site" -e "access-control-allow-origin: *" <<<"$answer"; then
        problem "media-rules: the storage of films does not answer the pages of the site"
      fi
      ;;
    "") ;;
    *) problem "media-storage: $status for the film of a published lesson" ;;
  esac
fi

# YouTube, only with a key: without one nobody expects an answer. Both columns
# hold the last good time, and youtube_live forgets it when there is no channel.
if [ -n "$(env_value "$ROOT/env/providers.env" YOUTUBE_API_KEY)" ]; then
  waiting youtube-live "SELECT count(*) FROM youtube_live
    WHERE checked_at < now() - interval '30 minutes' OR failed_at < now() - interval '30 minutes'"
  waiting youtube-sync "SELECT count(*) FROM series
    WHERE sync_enabled AND deleted_at IS NULL AND COALESCE(last_synced_at, created_at) < now() - interval '24 hours'"
fi

# clock: a code that expires, a signed address and a certificate all need it.
# Without an answer there is nothing to compare with.
there="$(curl --silent --head --max-time 10 https://www.cloudflare.com/cdn-cgi/trace | tr -d '\r' | sed -n 's/^date: //Ip' | head -n 1)" || there=""
if [ -n "$there" ]; then
  off="$(seconds_since "$there")"
  if [ "${off#-}" -gt 60 ]; then problem "clock: $off seconds off"; fi
fi

# release-stopped
if stopped_release; then
  problem "release-stopped: $(release_get commit) at \"$(release_get step)\""
elif [ -f "$RELEASE" ] && [ "$(seconds_since "$(release_get started_at)")" -gt 1800 ]; then
  problem "release-stopped: $(release_get commit) runs for more than 30 minutes"
elif [ -f "$PAGE" ] && [ $((time - $(stat --format %Y "$PAGE"))) -gt 1800 ]; then
  problem "release-stopped: the maintenance page is on for more than 30 minutes"
fi

# certificate
for name in origin cloudflare release-check redis edge-ca redis-ca; do
  if ! openssl x509 -in "$ROOT/tls/$name.crt" -noout -checkend $((60 * 86400)) >/dev/null 2>&1; then
    problem "certificate $name: $(openssl x509 -in "$ROOT/tls/$name.crt" -noout -enddate 2>/dev/null | sed 's/notAfter=/ends on /' || true)"
  fi
done

if [ "${#problems[@]}" -eq 0 ]; then
  step "fine"
  ping PING_HOST_URL
else
  text="$(printf '%s\n' "${problems[@]}")"
  printf '%s\n' "$text"
  ping PING_HOST_URL "$text"
fi
