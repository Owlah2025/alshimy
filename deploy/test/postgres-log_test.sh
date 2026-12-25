#!/usr/bin/env bash
#
# postgres-log_test.sh — what PostgreSQL writes into its log when a row breaks a
# rule, with the image and the command of deploy/compose.yaml and of
# backend/docker-compose.yml: the rule, and nothing of the row. A row can be a
# question with the address of who asked (specs/006-ask-the-sheikh/research.md, R1).
#
# The same without the setting shows the row, so the test would notice.

set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/../.." && pwd)"
WORK="$(mktemp -d)"
NAME="alshimy-postgres-log-$$"
trap 'docker rm -f "$NAME" >/dev/null 2>&1 || true; rm -rf "$WORK"' EXIT

fail() { echo "postgres-log-test: $1" >&2; exit 1; }

# broken_rules IMAGE ARGUMENTS… : the log after three rows were refused.
broken_rules() {
  local image="$1" tries=0
  shift
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  docker run -d --name "$NAME" --network none --tmpfs /var/lib/postgresql/data -e POSTGRES_PASSWORD=made-up "$image" "$@" >/dev/null
  # Over the network: the image listens on its socket only while it makes the database.
  until docker exec "$NAME" pg_isready -q -h 127.0.0.1 -U postgres; do
    tries=$((tries + 1))
    [ "$tries" -lt 60 ] || fail "PostgreSQL does not start"
    sleep 1
  done
  # The values go beside the statement, as the program sends them.
  docker exec -i "$NAME" psql -q -h 127.0.0.1 -U postgres >/dev/null 2>&1 <<'SQL' || true
CREATE TABLE asked (email text UNIQUE NOT NULL, body text NOT NULL CONSTRAINT body_length CHECK (length(body) > 40));
INSERT INTO asked VALUES ($1, $2) \bind 'marked-address@example.com' 'marked question that is long enough for the rule' \g
INSERT INTO asked VALUES ($1, $2) \bind 'marked-address@example.com' 'marked question' \g
INSERT INTO asked VALUES ($1, $2) \bind 'marked-address@example.com' 'marked question that is long enough for the rule' \g
INSERT INTO asked VALUES ($1, NULL) \bind 'marked-address@example.com' \g
SQL
  docker logs "$NAME" 2>&1
}

# Neither the image nor the command holds a secret, so nothing has to be made up.
stack() { docker compose -f "$1" config --no-interpolate --no-env-resolution --format json | jq -c .services.postgres; }
stack "$REPO/deploy/compose.yaml" >"$WORK/server.json"
stack "$REPO/backend/docker-compose.yml" >"$WORK/local.json"

for stack in server local; do
  image="$(jq -r .image "$WORK/$stack.json")"
  mapfile -t command < <(jq -r '.command // [] | .[]' "$WORK/$stack.json")
  broken_rules "$image" "${command[@]}" >"$WORK/log"
  for rule in body_length asked_email_key not-null; do
    grep -q -- "$rule" "$WORK/log" || { cat "$WORK/log" >&2; fail "$stack: the log does not name the rule $rule"; }
  done
  if grep -n marked "$WORK/log" >&2; then fail "$stack: the log shows a row that was refused"; fi
done

broken_rules "$image" >"$WORK/log"
[ "$(grep -c marked "$WORK/log")" -ge 3 ] || { cat "$WORK/log" >&2; fail "without the setting the log shows no row either, so this test shows nothing"; }

echo "postgres-log-test: ok"
