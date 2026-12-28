#!/usr/bin/env bash
#
# backup.sh — a copy of the database, encrypted, in the bucket alshimy-backups
# (specs/009-deployment/contracts/operations.md; what is in it: data-model.md).
#
#   backup.sh                    every night: daily/, and on Sundays weekly/ too
#   backup.sh --for-release      started by release.sh only: releases/
#   backup.sh --before-restore   started by restore.sh only: releases/
#
# state/last-backup.json names the newest finished one.

set -euo pipefail
umask 077

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"

MODE="${1:-nightly}"
AT="starting"
FINISHED=no
WORK=""

# at STEP: what the message says when this step fails.
at() {
  AT="$1"
  step "$1"
}

ended() {
  local code=$?
  [ -z "$WORK" ] || rm -rf "$WORK"
  if [ "$FINISHED" = no ]; then
    step "failed: $AT" >&2
    # A release says itself what became of it.
    if [ "$MODE" = nightly ]; then ping PING_BACKUP_URL "backup failed: $AT"; fi
    if [ "$code" -ne 2 ]; then code=1; fi
  fi
  exit "$code"
}
trap ended EXIT

case "$MODE" in
  nightly)
    at "waiting for the lock"
    lock 3600
    AT="a release stopped half-way, and a copy of this database must not become the newest"
    [ ! -f "$RELEASE" ]
    ;;
  --for-release) inside_release || stop 2 "--for-release is for a running release" ;;
  --before-restore) inherited_lock || stop 2 "--before-restore is for restore.sh" ;;
  *) stop 2 "unknown: $MODE" ;;
esac

time="$(date -u +%Y-%m-%dT%H%M%SZ)"
case "$MODE" in
  nightly) name="$time" folders=(daily) ;;
  --for-release) name="$time-$(release_get commit)" folders=(releases) ;;
  --before-restore) name="$time-before-restore" folders=(releases) ;;
esac
if [ "$MODE" = nightly ] && [ "$(TZ=Africa/Cairo date +%u)" = 7 ]; then folders+=(weekly); fi

rm -rf "$ROOT"/backups/.new.*
WORK="$(mktemp -d "$ROOT/backups/.new.XXXXXX")"

at "copying the database"
before="$(counts alshimy)"
version="$(sql alshimy 'SELECT version FROM schema_migrations WHERE NOT dirty')"
[ -n "$version" ]
in_postgres pg_dump --username alshimy --dbname alshimy --format=custom --no-owner --no-privileges </dev/null >"$WORK/dump"
after="$(counts alshimy)"

at "reading the copy"
in_postgres pg_restore --list <"$WORK/dump" >/dev/null
size="$(stat -c %s "$WORK/dump")"
last="$(jq -r '.dump_bytes // 0' "$STATE/last-backup.json" 2>/dev/null || echo 0)"
AT="the copy is less than half as large as the last one"
[ $((size * 2)) -gt "$last" ]

at "encrypting"
image="$(docker inspect --format '{{.Config.Image}}' "$(container api)")"
migration="$(docker run --rm --network none "$image" sh -c 'ls internal/db/migrations' \
  | sed -n "s/^\(0*${version}_.*\)\.up\.sql\$/\1/p")"
jq -n --arg time "$(now)" --argjson version "$version" --arg migration "$migration" \
  --arg sha "$(sha256sum "$WORK/dump" | cut -d ' ' -f 1)" --argjson before "$before" --argjson after "$after" \
  '{format: 1, time: $time, schema_version: $version, migration: $migration, sha256: $sha, before: $before, after: $after}' \
  >"$WORK/numbers"
recipient="$(env_value "$ROOT/env/backup.env" BACKUP_AGE_RECIPIENT)"
age --encrypt --recipient "$recipient" --output "$WORK/$name.dump.age" "$WORK/dump"
age --encrypt --recipient "$recipient" --output "$WORK/$name.json.age" "$WORK/numbers"
rm "$WORK/dump" "$WORK/numbers"

for folder in "${folders[@]}"; do
  at "uploading to $folder/"
  for file in "$name.dump.age" "$name.json.age"; do
    bucket copyto "$WORK/$file" "backup:$(bucket_name)/$folder/$file"
    there="$(bucket lsjson "backup:$(bucket_name)/$folder/$file" | jq -r '.[0].Size')"
    [ "$there" = "$(stat -c %s "$WORK/$file")" ]
  done
done

at "writing it down"
mv "$WORK/$name.dump.age" "$WORK/$name.json.age" "$ROOT/backups/"
jq -n --arg name "${folders[0]}/$name" --arg time "$(now)" --argjson bytes "$size" \
  '{name: $name, finished_at: $time, dump_bytes: $bytes}' >"$STATE/last-backup.json.new"
mv "$STATE/last-backup.json.new" "$STATE/last-backup.json"
# The one before goes, except a state that a release may have to return to.
for file in "$ROOT"/backups/*.age; do
  kept="$(basename "$file")"
  kept="${kept%.dump.age}"
  kept="${kept%.json.age}"
  case "$kept" in
    "$name" | "$(basename "$(release_get backup)")" | "$(basename "$(release_get chosen)")") ;;
    *) rm "$file" ;;
  esac
done

FINISHED=yes
# For the board of the panel (spec 006). The copy is made: it does not fail when
# this database, or an older one without the table, does not take the note.
sql alshimy "INSERT INTO service_checks (name, ok, detail) VALUES ('backup', true, jsonb_build_object('name', '${folders[0]}/$name'))
  ON CONFLICT (name) DO UPDATE SET ok = true, detail = excluded.detail, checked_at = now()" 2>/dev/null \
  || step "the board of the panel was not told"
if [ "$MODE" = nightly ]; then ping PING_BACKUP_URL; fi
step "done: ${folders[0]}/$name"
