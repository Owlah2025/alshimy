#!/usr/bin/env bash
#
# restore.sh — brings a copy of the database back
# (specs/009-deployment/contracts/operations.md).
#
#   restore.sh --list                       the copies in the bucket
#   restore.sh --newest [--replace]         the newest of daily/
#   restore.sh --name NAME [--replace]      one of the list, such as daily/2026-12-23T010000Z
#   restore.sh --for-release backup|chosen  started by release.sh only
#
# The copy goes into a new database beside the present one. Only when its numbers
# are right do the two change names, so a restore that fails destroys nothing.
# Over a database that holds accounts it needs --replace and asks for the date.

set -euo pipefail
umask 077

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"

WANT="${1:-}"
NAME=""
REPLACE=no
WORK=""
trap '[ -z "$WORK" ] || rm -rf "$WORK"' EXIT

list() { bucket lsf --recursive --files-only "backup:$(bucket_name)" | sed -n 's/\.dump\.age$//p' | sort; }

case "$WANT" in
  --list)
    bucket lsjson --recursive --files-only "backup:$(bucket_name)" \
      | jq -r '.[] | select(.Path | endswith(".dump.age")) | "\(.Path | rtrimstr(".dump.age"))\t\(.Size) bytes"' | sort
    exit 0
    ;;
  --newest) shift ;;
  --name)
    NAME="${2:-}"
    [[ "$NAME" =~ ^(daily|weekly|releases)/[A-Za-z0-9-]+$ ]] || stop 2 "--name needs a name of the list"
    shift 2
    ;;
  --for-release)
    word="${2:-}"
    case "$word" in backup | chosen) ;; *) stop 2 "--for-release takes backup or chosen" ;; esac
    [ $# -eq 2 ] || stop 2 "--for-release takes one word"
    inside_release || stop 2 "--for-release is for a running release"
    [ -f "$PAGE" ] || stop 2 "the maintenance page is off, so a visitor may have written"
    [ -z "$(release_get opened)" ] || stop 2 "this release has opened the site, so a visitor may have written"
    NAME="$(release_get "$word")"
    [ -n "$NAME" ] || stop 2 "release.json names no $word"
    shift 2
    ;;
  *) stop 2 "one of --list, --newest, --name NAME" ;;
esac
if [ "${1:-}" = --replace ]; then
  REPLACE=yes
  shift
fi
[ $# -eq 0 ] || stop 2 "unknown: $1"

for service in api worker; do
  if [ "$WANT" = --for-release ] && running "$service"; then stop 2 "$service is running"; fi
done
running postgres || stop 2 "PostgreSQL is not running"

if [ "$WANT" != --for-release ]; then
  lock 60 || stop 2 "a release or a backup is running"
  if [ "$WANT" = --newest ]; then NAME="$(list | grep '^daily/' | tail -n 1)" || stop 2 "there is no copy in daily/"; fi
  if has_accounts; then
    [ "$REPLACE" = yes ] || stop 2 "this database holds accounts; to replace it add --replace"
    day="$(basename "$NAME")"
    day="${day%%T*}"
    printf 'Everything written after %s will be gone. Type the date of the copy (%s): ' "$NAME" "$day"
    read -r typed
    [ "$typed" = "$day" ] || stop 2 "another date; nothing was changed"
  fi
fi

WORK="$(mktemp -d "$ROOT/backups/.restore.XXXXXX")"
base="$(basename "$NAME")"
step "taking $NAME"
for file in "$base.dump.age" "$base.json.age"; do
  if [ -f "$ROOT/backups/$file" ]; then
    cp "$ROOT/backups/$file" "$WORK/$file"
  else
    bucket copyto "backup:$(bucket_name)/$(dirname "$NAME")/$file" "$WORK/$file"
  fi
done
age --decrypt --identity "$ROOT/env/backup.key" --output "$WORK/dump" "$WORK/$base.dump.age"
age --decrypt --identity "$ROOT/env/backup.key" --output "$WORK/numbers" "$WORK/$base.json.age"
[ "$(sha256sum "$WORK/dump" | cut -d ' ' -f 1)" = "$(jq -r .sha256 "$WORK/numbers")" ] \
  || stop "$([ "$WANT" = --for-release ] && echo 2 || echo 1)" "the copy is damaged: another SHA-256"

if [ "$WANT" != --for-release ]; then
  if has_accounts; then
    step "keeping a copy of the present state"
    "$(dirname "$0")/backup.sh" --before-restore
  fi
  step "maintenance page on, api and worker stopped"
  page_on
  for service in api worker; do
    id="$(container "$service")"
    [ -z "$id" ] || docker stop "$id" >/dev/null 9>&-
  done
fi

step "restoring beside the present database"
sql postgres 'DROP DATABASE IF EXISTS alshimy_restored WITH (FORCE)'
sql postgres 'DROP DATABASE IF EXISTS alshimy_before WITH (FORCE)'
sql postgres 'CREATE DATABASE alshimy_restored'
in_postgres pg_restore --username alshimy --dbname alshimy_restored --exit-on-error --no-owner --no-privileges <"$WORK/dump"

step "comparing its numbers"
jq -e --argjson now "$(counts alshimy_restored)" '
  . as $n | [$n.before | keys[]] | all(. as $t | $now[$t] >= ([$n.before[$t], $n.after[$t]] | min) and $now[$t] <= ([$n.before[$t], $n.after[$t]] | max))
' "$WORK/numbers" >/dev/null || stop 1 "the restored database has other row counts; the present one is untouched"
[ "$(sql alshimy_restored 'SELECT version FROM schema_migrations WHERE NOT dirty')" = "$(jq -r .schema_version "$WORK/numbers")" ] \
  || stop 1 "the restored database has another version; the present one is untouched"

step "changing the names"
sql postgres "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname IN ('alshimy', 'alshimy_restored')" >/dev/null
sql postgres 'BEGIN; ALTER DATABASE alshimy RENAME TO alshimy_before; ALTER DATABASE alshimy_restored RENAME TO alshimy; COMMIT'
sql postgres 'DROP DATABASE alshimy_before WITH (FORCE)'
# backup.sh refuses a copy of less than half the last one's size. From here on
# that is the size of this copy, which can be much smaller than what it replaced.
if [ -f "$STATE/last-backup.json" ]; then
  jq --argjson bytes "$(stat -c %s "$WORK/dump")" '.dump_bytes = $bytes' "$STATE/last-backup.json" >"$STATE/last-backup.json.new"
  mv "$STATE/last-backup.json.new" "$STATE/last-backup.json"
fi

if [ "$WANT" = --for-release ]; then
  step "done: $NAME"
else
  # The state that a stopped release wanted to return to is gone.
  rm -f "$RELEASE"
  # Not "release.sh restart": the copy can be older than the version that runs,
  # and only a release brings a database up to it.
  step "done: $NAME. The maintenance page is on. This starts the site and opens it:"
  echo "$ROOT/releases/current/scripts/release.sh $(current)"
fi
