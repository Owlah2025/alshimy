#!/usr/bin/env bash
#
# release.sh — puts a version on the site, and brings the last one back when it
# does not work (specs/009-deployment/contracts/operations.md).
#
#   release.sh COMMIT                            a new version
#   release.sh --rollback                        the version before the newest live one
#   release.sh --rollback --restore-backup NAME  the same with the database of a
#                                                copy; on the server's console only
#   release.sh restart                           after a change of an env file
#   release.sh --install COMMIT                  the first version on an empty server
#   release.sh --status                          what runs
#
# 0 done, 1 failed and the version before answers, 2 refused and nothing tried,
# 3 failed and the site needs a person.

set -euo pipefail
umask 022

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
SCRIPTS="$(cd "$(dirname "$0")" && pwd)"
HISTORY="$ROOT/releases/history.jsonl"

MODE="" COMMIT="" CHOSEN=""
case "${1:-}" in
  --install)
    [ $# -ge 2 ] || stop 2 "--install needs a commit"
    MODE=install COMMIT="$2"
    shift 2
    ;;
  --rollback)
    MODE=rollback
    shift
    if [ "${1:-}" = --restore-backup ]; then
      CHOSEN="${2:-}"
      [[ "$CHOSEN" =~ ^(daily|weekly|releases)/[A-Za-z0-9-]+$ ]] || stop 2 "--restore-backup needs a name of \"restore.sh --list\""
      shift 2
    fi
    ;;
  restart | --status)
    MODE="${1#--}"
    shift
    ;;
  '') stop 2 "a commit, --rollback, restart, --install or --status" ;;
  *)
    MODE=release COMMIT="$1"
    shift
    ;;
esac
[ $# -eq 0 ] || stop 2 "unknown: $1"
case "$MODE" in release | install) [[ "$COMMIT" =~ ^[0-9a-f]{40}$ ]] || stop 2 "a commit has 40 characters, 0-9 and a-f" ;; esac

CURRENT="$(current)"
STARTED="$(now)"
SITE="$(env_value "$ROOT/env/app.env" PUBLIC_ORIGIN)"
SITE="${SITE#https://}"
# How far this run is, and so what a failure means: "asking" changes nothing yet,
# "changing" leads to the way back, "opened" does not.
PHASE=asking
BEFORE="" AFTER="" PREVIOUS=""

# ---------------------------------------------------------------- questions

# schema_version COMMIT: the database's version, 0 for an empty one. Fails when a
# migration stopped half-way.
schema_version() {
  local said
  said="$(stack "$1" run --rm --no-deps -T api alshimy-migrate version </dev/null)" || return 1
  case "$said" in
    *"schema is uninitialized"*) echo 0 ;;
    *version=*) sed -n 's/.*version=\([0-9]*\) dirty=false.*/\1/p' <<<"$said" ;;
    *) return 1 ;;
  esac
}
newest_version() { stack "$1" run --rm --no-deps -T api alshimy-migrate max-version </dev/null; }

# image_of COMMIT SERVICE: what that version wants to run.
image_of() { stack "$1" config --format json | jq -r --arg service "$2" '.services[$service].image'; }
image_now() { docker inspect --format '{{.Config.Image}}' "$(container "$1")"; }

# ask CERTIFICATE ADDRESS CURL-ARGUMENTS…: a request to the site through Caddy on
# this machine. The certificate of the release checks passes the maintenance page,
# Cloudflare's arrives as a visitor does.
ask() {
  local certificate="$1" address="$2"
  shift 2
  curl --silent --max-time 25 --resolve "$SITE:443:127.0.0.1" --cacert "$ROOT/tls/origin.crt" \
    --cert "$ROOT/tls/$certificate.crt" --key "$ROOT/tls/$certificate.key" "$@" "https://$SITE$address"
}

# answers CERTIFICATE ADDRESS STATUS HAS HAS-NOT
answers() {
  local body status
  body="$(ask "$1" "$2" --write-out '\n%{http_code}')" || return 1
  status="${body##*$'\n'}"
  body="${body%$'\n'*}"
  [ "$status" = "$3" ] || return 1
  [ "$4" = - ] || [[ "$body" == *"$4"* ]] || return 1
  [ "$5" = - ] || [[ "$body" != *"$5"* ]]
}

# check COMMIT: every line of that version's checks.tsv once. Names the first that fails.
check() {
  local address status has hasnot map found id listed
  map="$(ask release-check /sitemap.xml)" || map=""
  while IFS=$'\t' read -r address status has hasnot; do
    case "$address" in
      '' | '#'*) continue ;;
      @worker)
        id="$(container worker)"
        FAILED="the worker"
        [ "$(docker inspect --format '{{.State.Health.Status}}' "$id")" = healthy ] || return 1
        # Without "grep -q": it would close the pipe before the log is written.
        docker logs "$id" 2>&1 | grep '"READY"' >/dev/null || return 1
        ;;
      @listed)
        FAILED="the header X-Robots-Tag"
        listed="$(ask release-check / --output /dev/null --dump-header - | grep -ci '^x-robots-tag:.*noindex' || true)"
        if [ "$(env_value "$ROOT/env/app.env" SITE_LISTED)" = yes ]; then [ "$listed" = 0 ]; else [ "$listed" = 1 ]; fi || return 1
        ;;
      @*)
        case "$address" in
          @series) found="$(grep -oE "https://$SITE/series/[^/<]+<" <<<"$map" | head -n 1 | tr -d '<' || true)" ;;
          @lesson) found="$(grep -oE "https://$SITE/series/[^/<]+/[0-9]+<" <<<"$map" | head -n 1 | tr -d '<' || true)" ;;
          *) FAILED="$address, which this script does not know" && return 1 ;;
        esac
        [ -n "$found" ] || continue
        FAILED="${address#@} of the site map"
        answers release-check "${found#"https://$SITE"}" "$status" "$has" "$hasnot" || return 1
        ;;
      *)
        FAILED="$address"
        answers release-check "$address" "$status" "$has" "$hasnot" || return 1
        ;;
    esac
  done <"$ROOT/releases/$1/checks.tsv"
}

# visitor: a request as it comes from Cloudflare.
visitor() {
  local try
  for try in 1 2 3 4 5; do
    if answers cloudflare / 200 'أحمد بن علي الشيمي' 'الموقع في صيانة قصيرة'; then return 0; fi
    [ "$try" = 5 ] || sleep 1
  done
  return 1
}

# ---------------------------------------------------------------- steps

# Step 2.
ready() {
  local file name free
  free="$(df --output=avail --block-size=G "$ROOT" | tail -n 1 | tr -dc 0-9)"
  [ "$free" -ge 10 ] || stop 2 "less than 10 GB free on the disk"
  for file in app generated providers backup; do
    [ -f "$ROOT/env/$file.env" ] || stop 2 "env/$file.env is missing"
    while IFS= read -r name; do
      # What Compose may leave empty, the owner may too.
      if grep -qF "\${$name:-}" "$ROOT/releases/$1/compose.yaml"; then continue; fi
      [ -n "$(env_value "$ROOT/env/$file.env" "$name")" ] || stop 2 "$name has no value in env/$file.env"
    done < <(grep -oE '^[A-Z0-9_]+=' "$ROOT/releases/$1/env/$file.env.example" | tr -d =)
  done
  for file in origin.crt origin.key edge-ca.crt release-check.crt cloudflare.crt redis.crt redis-ca.crt; do
    [ -f "$ROOT/tls/$file" ] || stop 2 "tls/$file is missing"
  done
}

# film_at_work: a film in preparation begins again after a release, and that is
# one of its three tries. Nobody can wait for it here: GitHub ends a release after
# 30 minutes.
film_at_work() {
  [ "$(sql alshimy "SELECT count(*) FROM media_asset_versions WHERE kind = 'VIDEO' AND state = 'PROCESSING'" 2>/dev/null || echo 0)" != 0 ]
}

# Step 3: the folder of the commit.
folder() {
  local target="$ROOT/releases/$1"
  [ ! -d "$target" ] || return 0
  rm -rf "$target.new"
  mkdir "$target.new"
  git -C "$ROOT/repo" fetch --quiet origin +refs/heads/main:refs/remotes/origin/main
  git -C "$ROOT/repo" archive "$1:deploy" | tar -x -C "$target.new"
  mv "$target.new" "$target"
}
settings() {
  stack "$1" run --rm --no-deps -T api alshimy-api -check-config </dev/null || stop 2 "the API refuses its settings"
  stack "$1" run --rm --no-deps -T worker alshimy-worker -check-config </dev/null || stop 2 "the worker refuses its settings"
}

# Step 6.
start() {
  local commit="$1" file service caddy_before
  release_note "starting ${commit:0:7}"
  docker run --rm --network none --volume "$ROOT/releases/$commit/caddy:/etc/caddy:ro" --volume "$ROOT/tls/origin.crt:/certs/origin.crt:ro" \
    --volume "$ROOT/tls/origin.key:/certs/origin.key:ro" --volume "$ROOT/tls/edge-ca.crt:/certs/edge-ca.crt:ro" \
    --env "SITE_LISTED=$(env_value "$ROOT/env/app.env" SITE_LISTED)" --env "HSTS_MAX_AGE=$(env_value "$ROOT/env/app.env" HSTS_MAX_AGE)" \
    "$(image_of "$commit" caddy)" caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null 2>&1 9>&- \
    || { step "Caddy refuses its file" >&2; return 1; }
  for file in "$ROOT/releases/$commit/caddy"/*; do
    cp "$file" "$ROOT/caddy/.new"
    mv "$ROOT/caddy/.new" "$ROOT/caddy/$(basename "$file")"
  done
  caddy_before="$(container caddy)"
  for service in "postgres redis" api worker web caddy; do
    # shellcheck disable=SC2086 # Two names in the first round.
    stack "$commit" up --detach --no-deps --pull never --wait --wait-timeout 110 $service
  done
  if [ "$(container caddy)" = "$caddy_before" ]; then
    stack "$commit" exec -T caddy caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile </dev/null >/dev/null 2>&1
  fi
}

# Step 7, first half: all checks pass within two minutes.
checks() {
  local until=$((SECONDS + 120))
  FAILED=""
  release_note "checking ${1:0:7}"
  until check "$1"; do
    if [ "$SECONDS" -ge "$until" ]; then
      step "a check fails: $FAILED" >&2
      return 1
    fi
    sleep 3
  done
}

# release_note STEP: into the log, and into release.json when there is one.
release_note() {
  step "$1"
  if [ -f "$RELEASE" ] && [ "$MODE" != restart ]; then release_set step "$1"; fi
}

# history RESULT COMMIT
history() {
  jq -nc --arg commit "$2" --arg started "$STARTED" --arg finished "$(now)" --arg result "$1" --arg before "$BEFORE" --arg after "$AFTER" \
    --arg backup "$(release_get backup)" --arg previous "$PREVIOUS" \
    '{commit: $commit, started_at: $started, finished_at: $finished, result: $result, schema_before: ($before | tonumber? // null),
      schema_after: ($after | tonumber? // null), backup: $backup, previous: $previous}' >>"$HISTORY"
}

point_current() {
  ln -sfn "$1" "$ROOT/releases/current.new"
  mv -T "$ROOT/releases/current.new" "$ROOT/releases/current"
}

keep_env() {
  rm -rf "$STATE/env-good.new"
  mkdir -m 700 "$STATE/env-good.new"
  cp -p "$ROOT"/env/{app,generated,providers,backup}.env "$STATE/env-good.new/"
  rm -rf "$STATE/env-good"
  mv "$STATE/env-good.new" "$STATE/env-good"
}

# clean: folders and images older than the last five versions. Nothing here can
# fail a release that is live.
clean() {
  local keep path commit image
  keep="$( (tac "$HISTORY" | jq -r .commit | awk '!seen[$0]++' | head -n 5; echo "$COMMIT"; echo "$PREVIOUS") )"
  for path in "$ROOT"/releases/*/; do
    commit="$(basename "$path")"
    if [ -L "${path%/}" ] || [[ ! "$commit" =~ ^[0-9a-f]{40}$ ]] || grep -qxF "$commit" <<<"$keep"; then continue; fi
    rm -rf "${path%/}"
    for image in alshimy-api alshimy-web; do docker image rm "ghcr.io/owlah2025/$image:$commit" >/dev/null 2>&1 || true; done
  done
}

# ---------------------------------------------------------------- the ways back

# to_the_start: the services stop, and the database is as it was when the backup
# in release.json was made. Without one nobody has changed it.
to_the_start() {
  release_note "back to the start"
  stack "$CURRENT" stop api worker web
  stack "$CURRENT" up --detach --no-deps --pull never --wait --wait-timeout 110 postgres redis
  if [ -n "$(release_get backup)" ]; then "$SCRIPTS/restore.sh" --for-release backup; fi
}

# way_back: step 8.
way_back() {
  release_set pid "$BASHPID"
  to_the_start
  start "$CURRENT"
  checks "$CURRENT"
  release_set opened "$(now)"
  page_off
  visitor
}

# open_again: after a failed restart the settings of the last good one.
settings_back() {
  local file
  for file in app generated providers backup; do
    if ! cmp -s "$ROOT/env/$file.env" "$STATE/env-good/$file.env"; then
      mv "$ROOT/env/$file.env" "$ROOT/env/$file.env.rejected"
      cp -p "$STATE/env-good/$file.env" "$ROOT/env/$file.env"
      step "env/$file.env is the last good one again; yours is $file.env.rejected"
    fi
  done
  start "$CURRENT"
  checks "$CURRENT"
  page_off
  visitor
}

needs_a_person() {
  page_on
  if [ -f "$RELEASE" ]; then release_set step failed; fi
  history failed "${COMMIT:-$CURRENT}" || true
  step "FAILED. The maintenance page is on and the site needs a person: deploy/RUNBOOK.md" >&2
  exit 3
}

ended() {
  local code=$?
  trap - EXIT
  trap '' INT TERM HUP
  [ "$code" -ne 0 ] || exit 0
  set +e
  case "$PHASE" in
    asking) exit 2 ;;
    opened) exit 3 ;;
    lost) needs_a_person ;;
  esac
  # A subshell of its own, so that its first failure ends it.
  if [ "$MODE" = restart ]; then
    step "the restart failed; the last good settings come back" >&2
    (set -e; settings_back)
  else
    step "the release failed; ${CURRENT:0:7} comes back" >&2
    (set -e; way_back)
  fi
  # shellcheck disable=SC2181 # "if" would switch off "set -e" inside.
  [ $? -eq 0 ] || needs_a_person
  if [ "$MODE" != restart ]; then
    history returned "$COMMIT"
    rm -f "$RELEASE"
  fi
  step "failed. ${CURRENT:0:7} answers again" >&2
  exit 1
}

# ---------------------------------------------------------------- status

if [ "$MODE" = status ]; then
  jq -rs '[.[] | select(.result == "live" or .result == "rolled_back" or .result == "returned")] | last
    | "last release: \(.commit) \(.result) at \(.finished_at)"' "$HISTORY" 2>/dev/null || echo "last release: none"
  echo "runs: ${CURRENT:-nothing}"
  echo "database version: $(sql alshimy 'SELECT version || CASE WHEN dirty THEN $$ (half-changed)$$ ELSE $$$$ END FROM schema_migrations' 2>/dev/null || echo unknown)"
  echo "last backup: $(jq -r '"\(.name) at \(.finished_at)"' "$STATE/last-backup.json" 2>/dev/null || echo none)"
  if film_at_work; then echo "a film is being prepared; a release now makes it begin again"; fi
  [ ! -f "$PAGE" ] || echo "the maintenance page is on"
  if stopped_release; then
    echo "a stopped release: $(release_get commit), at \"$(release_get step)\"$([ -z "$(release_get opened)" ] || echo ", after it had opened the site")"
  elif [ -f "$RELEASE" ]; then
    echo "a release is running: $(release_get commit), at \"$(release_get step)\""
  fi
  exit 0
fi

# ---------------------------------------------------------------- the release

trap ended EXIT
trap 'exit 143' INT TERM HUP

lock 0 || stop 2 "a release, a backup or a restore is running"

if [ "$MODE" = restart ]; then
  [ -n "$CURRENT" ] || stop 2 "nothing is released yet"
  [ ! -f "$RELEASE" ] || stop 2 "a release stopped half-way; release again or roll back first"
  COMMIT="$CURRENT"
fi

[ "$MODE" != release ] || [ -n "$CURRENT" ] || stop 2 "nothing is released yet; the first version needs --install"

# Where a rollback goes.
FINISH=live
if [ "$MODE" = rollback ]; then
  [ -n "$CURRENT" ] || stop 2 "nothing is released yet"
  if [ -f "$RELEASE" ] && [ -z "$CHOSEN" ]; then
    [ -z "$(release_get opened)" ] || stop 2 "the stopped release had opened the site: repair, then release the same commit again"
    [ -z "$(release_get backup)" ] || [ -f "$PAGE" ] \
      || stop 2 "needs the console: the maintenance page was taken off by hand, so visitors may have written"
    # Step 8 of the stopped release, and nothing else.
    COMMIT="$(release_get commit)"
    PHASE=lost
    release_set pid "$$"
    set +e
    (set -e; way_back)
    # shellcheck disable=SC2181 # As in ended().
    [ $? -eq 0 ] || needs_a_person
    set -e
    PREVIOUS="$CURRENT"
    history returned "$COMMIT"
    rm -f "$RELEASE"
    step "done. ${CURRENT:0:7} answers again"
    exit 0
  fi
  [ ! -f "$RELEASE" ] || stop 2 "a release stopped half-way; roll back without a backup's name first"
  COMMIT="$(jq -rs '[.[] | select(.result == "live")] | last | .previous // empty' "$HISTORY")"
  [ -n "$COMMIT" ] && [ -d "$ROOT/releases/$COMMIT" ] || stop 2 "there is no version before this one"
  [ "$COMMIT" != "$CURRENT" ] || stop 2 "the version before the newest one runs already"
  FINISH=rolled_back
fi

step "${MODE} ${COMMIT:0:7}"
if [ "$MODE" != install ] && film_at_work; then step "a film is being prepared. It stops now and begins again by itself, from the beginning"; fi
if [ "$MODE" != restart ]; then folder "$COMMIT"; fi
ready "$COMMIT"
stack "$COMMIT" pull --quiet --policy missing
settings "$COMMIT"
AFTER="$(newest_version "$COMMIT")"

# What ran before: for a second release of the same commit still the one before it.
PREVIOUS="$CURRENT"
if [ "$PREVIOUS" = "$COMMIT" ]; then
  PREVIOUS="$(jq -rs '[.[] | select(.result == "live")] | last | .previous // empty' "$HISTORY" 2>/dev/null || true)"
fi

if [ "$MODE" = install ]; then
  if [ -f "$HISTORY" ] && jq -es 'any(.[]; .result == "live")' "$HISTORY" >/dev/null; then stop 2 "this server has a released version; use release.sh COMMIT"; fi
  page_on
  stack "$COMMIT" up --detach --no-deps --pull never --wait --wait-timeout 110 postgres redis
  if has_accounts; then stop 2 "this database holds accounts"; fi
  PHASE=lost
  release_set commit "$COMMIT" started_at "$STARTED" pid "$$" step "a new database" backup "" chosen "" opened ""
  stack "$COMMIT" stop api worker
  sql postgres 'DROP DATABASE IF EXISTS alshimy WITH (FORCE)'
  sql postgres 'CREATE DATABASE alshimy'
  stack "$COMMIT" run --rm --no-deps -T api alshimy-migrate up </dev/null
  BEFORE=0
elif [ "$MODE" != restart ]; then
  # Step 4: first the stopped release, if there is one.
  kept=""
  if [ -f "$RELEASE" ]; then
    step "a release of $(release_get commit) had stopped at \"$(release_get step)\""
    if [ -n "$(release_get backup)" ] && [ -z "$(release_get opened)" ]; then
      [ -f "$PAGE" ] || stop 2 "needs the console: the maintenance page was taken off by hand, so visitors may have written"
      PHASE=lost
      release_set pid "$$" commit "$COMMIT"
      to_the_start
      kept="$(release_get backup)"
      PHASE=asking
    fi
  fi

  BEFORE="$(schema_version "$COMMIT")" || stop 2 "needs the console: the database is half-changed"
  [ -n "$BEFORE" ] || stop 2 "needs the console: the database is half-changed"
  if [ "$BEFORE" -gt "$AFTER" ] && [ -z "$CHOSEN" ]; then
    if [ "$MODE" = rollback ]; then
      made="$(jq -rs '[.[] | select(.result == "live")] | last | .backup // empty' "$HISTORY")"
      time="$(basename "$made")"
      time="$(sed -E 's/^([0-9-]{10})T([0-9]{2})([0-9]{2})([0-9]{2})Z.*/\1 \2:\3:\4+00/' <<<"$time")"
      if [ -n "$made" ]; then
        step "the backup made before that release: $made"
        for pair in audit_events:occurred_at accounts:created_at items:created_at series:created_at; do
          step "newer than it: $(sql alshimy "SELECT count(*) FROM ${pair%%:*} WHERE ${pair##*:} > '$time'") ${pair%%:*}"
        done
        step "on the server's console: release.sh --rollback --restore-backup $made"
      fi
    fi
    stop 2 "needs the console: the database is newer than ${COMMIT:0:7}"
  fi
  data=same
  for service in postgres redis; do
    want="$(image_of "$COMMIT" "$service")"
    have="$(image_now "$service")"
    if [ "$want" != "$have" ]; then data=other; fi
    if [ "$service" = postgres ] && [ "$(sed -E 's/.*:([0-9]+).*@.*/\1/' <<<"$want")" != "$(sed -E 's/.*:([0-9]+).*@.*/\1/' <<<"$have")" ]; then
      stop 2 "needs the console: another main version of PostgreSQL"
    fi
  done

  if [ -n "$CHOSEN" ]; then
    day="$(basename "$CHOSEN")"
    day="${day%%T*}"
    printf 'The database goes back to %s, and everything written since then is gone. Type the date of the copy (%s): ' "$CHOSEN" "$day"
    read -r typed
    [ "$typed" = "$day" ] || stop 2 "another date; nothing was changed"
  fi

  release_set commit "$COMMIT" started_at "$STARTED" pid "$$" step "prepared" backup "$kept" chosen "" opened ""
  PHASE=changing

  # Step 5.
  if [ "$BEFORE" != "$AFTER" ] || [ "$data" = other ] || [ -n "$CHOSEN" ]; then
    release_note "maintenance page on"
    page_on
    stack "$CURRENT" stop api worker
    if [ -z "$kept" ]; then
      release_note "backup"
      "$SCRIPTS/backup.sh" --for-release
      release_set backup "$(jq -r .name "$STATE/last-backup.json")"
    fi
    if [ -n "$CHOSEN" ]; then
      release_set chosen "$CHOSEN"
      "$SCRIPTS/restore.sh" --for-release chosen
    fi
    if [ "$BEFORE" -lt "$AFTER" ]; then
      release_note "changing the database"
      stack "$COMMIT" run --rm --no-deps -T api alshimy-migrate up </dev/null
    fi
  fi
else
  # After restore.sh the database can be older than the version that runs, and a
  # restart changes no database. Without an answer the start says what is wrong.
  have="$(sql alshimy 'SELECT version FROM schema_migrations' 2>/dev/null || true)"
  if [ -n "$have" ] && [ "$have" != "$AFTER" ]; then
    stop 2 "the database has version $have and ${COMMIT:0:7} needs $AFTER; this brings it there: release.sh $COMMIT"
  fi
  AFTER=""
  PHASE=changing
fi

start "$COMMIT"
checks "$COMMIT"

had_page=no
if [ -f "$PAGE" ]; then had_page=yes; fi
if [ "$MODE" != restart ]; then
  release_set opened "$(now)" step "opened"
  # From here on nothing is restored. Without a page nothing was named, so the
  # way back is still open.
  if [ "$had_page" = yes ]; then PHASE=lost; fi
fi
page_off
if ! visitor; then
  step "a visitor's request fails" >&2
  exit 1
fi
PHASE=opened

if [ "$MODE" != restart ]; then
  history "$FINISH" "$COMMIT"
  point_current "$COMMIT"
  rm -f "$RELEASE"
fi
keep_env
clean || true
step "done. ${COMMIT:0:7} is live"
