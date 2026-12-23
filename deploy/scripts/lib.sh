#!/usr/bin/env bash
#
# lib.sh — what the scripts on the server share. It is read, not started.
#
# Exit codes of all of them (specs/009-deployment/contracts/operations.md):
#   0 done, 1 failed and the site is as before, 2 refused and nothing was tried,
#   3 failed and the site needs a person.

# The folder of everything on the server; the tests give another one.
ROOT="${ALSHIMY_ROOT:-/srv/alshimy}"
STATE="$ROOT/state"
RELEASE="$STATE/release.json"
PAGE="$STATE/page/maintenance"
TABLES="accounts series items media_assets site_settings admin_entries audit_events"

step() { printf '%s: %s\n' "$(basename "$0" .sh)" "$1"; }

# stop CODE MESSAGE
stop() {
  printf '%s: %s\n' "$(basename "$0" .sh)" "$2" >&2
  exit "$1"
}

now() { date -u +%Y-%m-%dT%H:%M:%SZ; }

# env_value FILE NAME: the value of a name in an env file, without its quotes.
# Empty when the name is missing. For use inside a script, never for output.
env_value() {
  local line
  line="$(grep -E "^[[:space:]]*(export[[:space:]]+)?$2=" "$1" 2>/dev/null | tail -n 1)" || return 0
  line="${line#*=}"
  line="${line%$'\r'}"
  case "$line" in
    \'*\') line="${line#\'}" && line="${line%\'}" ;;
    \"*\") line="${line#\"}" && line="${line%\"}" ;;
  esac
  printf '%s' "$line"
}

# compose FOLDER ARGUMENTS…: Docker Compose with the project of a release's
# folder and the env files of the server. COMMIT has to be set. A program that
# outlives the script must not hold its lock, so descriptor 9 is closed.
# compose.override.yaml exists in a rehearsal only.
compose() {
  local folder="$1" files
  shift
  files=(--file "$folder/compose.yaml")
  if [ -f "$ROOT/compose.override.yaml" ]; then files+=(--file "$ROOT/compose.override.yaml"); fi
  ALSHIMY_ROOT="$ROOT" docker compose --progress quiet --env-file "$ROOT/env/app.env" --env-file "$ROOT/env/generated.env" \
    --env-file "$ROOT/env/providers.env" "${files[@]}" "$@" 9>&-
}

# stack COMMIT ARGUMENTS…: the same for a released version.
stack() {
  local commit="$1"
  shift
  COMMIT="$commit" compose "$ROOT/releases/$commit" "$@"
}

# The commit that last opened the site, or nothing.
current() { basename "$(readlink "$ROOT/releases/current" 2>/dev/null || true)"; }

# container SERVICE: its container, running or not. Asked of Docker itself, so a
# mistake in an env file does not stop a backup.
container() {
  docker ps --all --quiet --filter label=com.docker.compose.project=alshimy \
    --filter "label=com.docker.compose.service=$1" --filter label=com.docker.compose.oneoff=False | head -n 1
}

# running SERVICE
running() {
  local id
  id="$(container "$1")"
  [ -n "$id" ] && [ "$(docker inspect --format '{{.State.Running}}' "$id")" = true ]
}

# in_postgres PROGRAM ARGUMENTS…: a program of the database's own image, as its
# only administrator, over the socket.
in_postgres() {
  local id
  id="$(container postgres)"
  [ -n "$id" ] || { echo "PostgreSQL is not running" >&2; return 1; }
  docker exec --interactive "$id" "$@" 9>&-
}

# sql DATABASE STATEMENT
sql() { in_postgres psql --username alshimy --dbname "$1" --no-psqlrc --quiet --tuples-only --no-align --set ON_ERROR_STOP=1 --command "$2" </dev/null; }

# counts DATABASE: {"accounts": 4, …}
counts() {
  local table list=()
  for table in $TABLES; do list+=("'$table', (SELECT count(*) FROM $table)"); done
  sql "$1" "SELECT json_build_object($(IFS=,; echo "${list[*]}"))"
}

# has_accounts: somebody uses this database already. What follows a "no" replaces
# the database, so a question without an answer ends the script.
has_accounts() {
  local answer unknown="the database does not say whether it holds accounts; nothing was changed"
  # A first installation that stopped between two steps has no database at all.
  answer="$(sql postgres "SELECT count(*) FROM pg_database WHERE datname = 'alshimy'")" || stop 2 "$unknown"
  [ "$answer" = 1 ] || return 1
  answer="$(sql alshimy "SELECT to_regclass('public.accounts') IS NOT NULL")" || stop 2 "$unknown"
  [ "$answer" = t ] || return 1
  answer="$(sql alshimy 'SELECT count(*) > 0 FROM accounts')" || stop 2 "$unknown"
  [ "$answer" = t ]
}

# The lock (contracts/operations.md, "The lock"). lock SECONDS waits that long.
lock() {
  exec 9>>"$STATE/release.lock"
  flock --exclusive --wait "$1" 9
}

# inherited_lock: true when descriptor 9 is the lock of the program that started
# this one, and is held.
inherited_lock() {
  [ "$(readlink "/proc/$$/fd/9" 2>/dev/null)" = "$(readlink -f "$STATE/release.lock")" ] && flock --exclusive --nonblock 9
}

# inside_release: true when a running release started this script.
inside_release() {
  [ -f "$RELEASE" ] && [ "$(release_get pid)" = "$PPID" ] && inherited_lock
}

# release_get NAME: a field of release.json, or nothing.
release_get() { [ ! -f "$RELEASE" ] || jq -r --arg name "$1" '.[$name] // empty' "$RELEASE"; }

# release_set NAME VALUE …: changes fields; an empty value takes one away. The
# file is written new and renamed, so a power cut leaves the old or the new one.
release_set() {
  local json
  json="$(cat "$RELEASE" 2>/dev/null || echo '{}')"
  while [ $# -gt 0 ]; do
    json="$(jq --arg name "$1" --arg value "$2" 'if $value == "" then del(.[$name]) else .[$name] = $value end' <<<"$json")"
    shift 2
  done
  printf '%s\n' "$json" >"$RELEASE.new"
  sync "$RELEASE.new"
  mv "$RELEASE.new" "$RELEASE"
  sync "$STATE"
}

# stopped_release: release.json is there and its process is not. After a restart
# of the server another program may have its number.
stopped_release() {
  [ -f "$RELEASE" ] && ! tr '\0' ' ' 2>/dev/null <"/proc/$(release_get pid)/cmdline" | grep -q 'release\.sh'
}

page_on() { touch "$PAGE" && sync "$STATE/page"; }
page_off() { rm -f "$PAGE"; }

# ping NAME [PROBLEM]: a sign of life to the monitor, or "failed" with the reason.
# A monitor that does not answer stops nothing: the missing sign is the alert.
ping() {
  local address
  address="$(env_value "$ROOT/env/backup.env" "$1")"
  [ -n "$address" ] || return 0
  if [ -n "${2:-}" ]; then
    curl --silent --show-error --max-time 10 --retry 3 --output /dev/null --data-raw "$2" "$address/fail" || true
  else
    curl --silent --show-error --max-time 10 --retry 3 --output /dev/null "$address" || true
  fi
}

# bucket ARGUMENTS…: rclone, with the bucket of the copies as "backup:". The key
# goes through the surroundings and into no argument.
bucket() {
  RCLONE_CONFIG=/dev/null RCLONE_CONFIG_BACKUP_TYPE=s3 RCLONE_CONFIG_BACKUP_PROVIDER=Cloudflare RCLONE_CONFIG_BACKUP_REGION=auto \
    RCLONE_CONFIG_BACKUP_NO_CHECK_BUCKET=true \
    RCLONE_CONFIG_BACKUP_ENDPOINT="$(env_value "$ROOT/env/backup.env" BACKUP_S3_ENDPOINT)" \
    RCLONE_CONFIG_BACKUP_ACCESS_KEY_ID="$(env_value "$ROOT/env/backup.env" BACKUP_ACCESS_KEY)" \
    RCLONE_CONFIG_BACKUP_SECRET_ACCESS_KEY="$(env_value "$ROOT/env/backup.env" BACKUP_SECRET_KEY)" \
    rclone --quiet --retries 3 --contimeout 20s "$@" 9>&-
}
bucket_name() { env_value "$ROOT/env/backup.env" BACKUP_BUCKET; }
