#!/usr/bin/env bash
#
# restore-test.sh — every Monday: opens the newest copy of the bucket in a
# database of its own and counts (specs/009-deployment/contracts/operations.md).
# The site's database is not touched. A copy that nobody ever opened is a hope,
# not a backup.

set -euo pipefail
umask 077

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"

NAME=alshimy-restore-test
AT="starting"
WORK=""
FINISHED=no
[ $# -eq 0 ] || stop 2 "takes no arguments"

at() {
  AT="$1"
  step "$1"
}
ended() {
  [ -z "$WORK" ] || rm -rf "$WORK"
  docker rm --force --volumes "$NAME" >/dev/null 2>&1 || true
  if [ "$FINISHED" = yes ]; then exit 0; fi
  step "failed: $AT" >&2
  ping PING_RESTORE_URL "restore-test failed: $AT"
  exit 1
}
trap ended EXIT

WORK="$(mktemp -d "$ROOT/backups/.test.XXXXXX")"
at "finding the newest copy"
newest="$(bucket lsf --files-only "backup:$(bucket_name)/daily" | sed -n 's/\.dump\.age$//p' | sort | tail -n 1)"
[ -n "$newest" ]
at "downloading daily/$newest"
for file in dump json; do bucket copyto "backup:$(bucket_name)/daily/$newest.$file.age" "$WORK/$file.age"; done
at "opening it"
for file in dump json; do age --decrypt --identity "$ROOT/env/backup.key" --output "$WORK/$file" "$WORK/$file.age"; done
[ "$(sha256sum "$WORK/dump" | cut -d ' ' -f 1)" = "$(jq -r .sha256 "$WORK/json")" ]

at "starting a database for it"
docker rm --force --volumes "$NAME" >/dev/null 2>&1 || true
# Nothing can reach it, so it needs no password. On the disk, not in memory: the
# memory of this server belongs to the site.
docker run --detach --name "$NAME" --network none --memory 512m --env POSTGRES_USER=alshimy --env POSTGRES_HOST_AUTH_METHOD=trust \
  "$(docker inspect --format '{{.Config.Image}}' "$(container postgres)")" >/dev/null
# The image starts PostgreSQL once to prepare it, on the socket only. This asks
# over the address, so it means the second start.
for _ in $(seq 1 60); do
  if docker exec "$NAME" pg_isready --quiet --host 127.0.0.1 --username alshimy; then break; fi
  sleep 1
done
docker exec "$NAME" pg_isready --quiet --host 127.0.0.1 --username alshimy

at "restoring"
# From here on in_postgres, sql and counts mean this database.
container() { echo "$NAME"; }
in_postgres pg_restore --username alshimy --dbname alshimy --exit-on-error --no-owner --no-privileges <"$WORK/dump"

at "counting its rows"
jq -e --argjson now "$(counts alshimy)" '
  . as $n | [$n.before | keys[]] | all(. as $t | $now[$t] >= ([$n.before[$t], $n.after[$t]] | min) and $now[$t] <= ([$n.before[$t], $n.after[$t]] | max))
' "$WORK/json" >/dev/null
at "comparing its version"
[ "$(sql alshimy 'SELECT version FROM schema_migrations WHERE NOT dirty')" = "$(jq -r .schema_version "$WORK/json")" ]

FINISHED=yes
ping PING_RESTORE_URL
step "done: daily/$newest can be restored"
