#!/usr/bin/env bash
#
# rehearsal-server.sh PART — the parts of the rehearsal that run on its server.
# rehearsal.sh makes the server and calls this. A part ends with 0 when it has
# seen everything that the table in specs/009-deployment/quickstart.md names.

set -euo pipefail
umask 022

SOURCE=/root/source
ROOT=/srv/alshimy
STATE="$ROOT/state"
KEYS=/root/key
HISTORY_FILE="$ROOT/releases/history.jsonl"
# shellcheck source=../scripts/lib.sh
. "$SOURCE/deploy/scripts/lib.sh"
# shellcheck source=/dev/null
[ ! -f /root/commits ] || . /root/commits

fail() { echo "  NOT SO: $1" >&2; exit 1; }
seen() { echo "  $1"; }
scripts() { echo "$ROOT/releases/current/scripts"; }

# ends CODE PROGRAM…: it ends with this code. Its words are kept in /tmp/said.
ends() {
  local want="$1" code=0
  shift
  "$@" >/tmp/said 2>&1 </dev/null || code=$?
  sed 's/^/    | /' /tmp/said
  cat /tmp/said >>/srv/world/log/scripts.log
  [ "$code" -eq "$want" ] || fail "$(basename "$1") ends with $code instead of $want"
}
said() { grep -qF -- "$1" /tmp/said || fail "nobody said \"$1\""; }

# github WORDS…: what deploy.yml does, with the deploy key.
github() { ssh -q -o BatchMode=yes -o StrictHostKeyChecking=no -i "$KEYS/deploy" deploy@127.0.0.1 "$@"; }
# asked CERTIFICATE ADDRESS CURL-ARGUMENTS…: straight to Caddy on this machine.
asked() {
  local certificate="$1" address="$2"
  shift 2
  curl -s --max-time 25 --resolve "alshimy.com:443:127.0.0.1" --resolve "www.alshimy.com:443:127.0.0.1" --cacert "$ROOT/tls/origin.crt" \
    --cert "$ROOT/tls/$certificate.crt" --key "$ROOT/tls/$certificate.key" "$@" "https://alshimy.com$address"
}
status_of() { asked "$1" "$2" -o /dev/null -w '%{http_code}'; }
address() { ip -4 -oneline address show eth0 | sed 's|.* inet \([0-9.]*\)/.*|\1|'; }
runs() { [ "$(current)" = "$1" ] || fail "$(current) runs, not $1"; [ "$(status_of cloudflare /)" = 200 ] || fail "a visitor gets $(status_of cloudflare /)"; }
page_is() { if [ "$1" = on ]; then [ -f "$PAGE" ] || fail "the maintenance page is off"; else [ ! -f "$PAGE" ] || fail "the maintenance page is on"; fi; }
version() { sql alshimy 'SELECT version FROM schema_migrations WHERE NOT dirty'; }
last() { tail -n 1 "$ROOT/releases/history.jsonl" | jq -r ".$1"; }
no_release() { [ ! -f "$RELEASE" ] || fail "release.json is still there"; }
now_ms() { date +%s%3N; }

# type_date NAME PROGRAM…: answers the question for the date of a copy.
type_date() {
  local day
  day="$(basename "$1")"
  shift
  printf '%s\n' "${day%%T*}" | "$@" >/tmp/said 2>&1 || { sed 's/^/    | /' /tmp/said; fail "$(basename "$1") ended with an error"; }
  sed 's/^/    | /' /tmp/said
}
# undo: back to the version and the database before the newest release.
undo() {
  local copy
  copy="$(jq -rs '[.[] | select(.result == "live")] | last | .backup' "$ROOT/releases/history.jsonl")"
  type_date "$copy" "$(scripts)/release.sh" --rollback --restore-backup "$copy"
}

# base: version B runs and nothing is half done.
base() {
  no_release
  page_is off
  [ "$(current)" = "$B" ] || ends 0 "$(scripts)/release.sh" "$B"
  runs "$B"
  [ "$(version)" = "$SCHEMA" ] || fail "the database has version $(version)"
}

# watch: asks for the front page as a visitor until watched. A line is: when,
# how long it took, both in milliseconds, and the status.
watch() {
  begun="$(now_ms)"
  echo "$begun 0 200" >/tmp/watched
  touch /tmp/watching
  while [ -f /tmp/watching ]; do
    asked_at="$(now_ms)"
    code="$(curl -s -o /dev/null --max-time 30 -w '%{http_code}' --resolve "alshimy.com:443:$(address)" https://alshimy.com/ || true)"
    echo "$asked_at $(($(now_ms) - asked_at)) $code" >>/tmp/watched
    sleep 0.1
  done &
}
# watched: puts into "gap" the longest time in milliseconds without the page. Not
# for use in "$(…)": a subshell cannot wait for the program that watches.
watched() {
  until [ "$(tail -n 1 /tmp/watched | cut -d ' ' -f 3)" = 200 ]; do
    [ $(($(now_ms) - begun)) -lt 900000 ] || fail "the visitor never saw the page again"
    sleep 0.2
  done
  rm -f /tmp/watching
  wait
  gap="$(awk '$3 == 200 && $2 > longest { longest = $2 }
    $3 != 200 && !since { since = $1 }
    $3 == 200 && since { if ($1 + $2 - since > longest) longest = $1 + $2 - since; since = 0 }
    END { print longest + 0 }' /tmp/watched)"
}

# stop_at CONDITION COMMIT: starts a release and kills it, with everything it
# started, as soon as the condition is true. That is what a power cut leaves.
stop_at() {
  local condition="$1" process one
  setsid "$ROOT/releases/current/scripts/release.sh" "$2" >/tmp/said 2>&1 </dev/null &
  process=$!
  until "$condition"; do
    kill -0 "$process" 2>/dev/null || { cat /tmp/said && fail "the release ended before: $condition"; }
    sleep 0.05
  done
  kill -KILL -- "-$process"
  for one in $(docker ps --quiet --filter label=com.docker.compose.oneoff=True); do docker kill "$one" >/dev/null 2>&1 || true; done
  wait "$process" 2>/dev/null || true
  sed 's/^/    | /' /tmp/said
  echo "    | (killed)"
}
half_changed() { [ "$(sql alshimy 'SELECT dirty FROM schema_migrations' 2>/dev/null)" = t ]; }
# shellcheck disable=SC2153 # GOOD comes from /root/commits.
migrated() { [ "$(release_get step)" = "starting ${GOOD:0:7}" ]; }
opened() { [ -n "$(release_get opened)" ] && [ ! -f "$PAGE" ]; }
copies() { "$(scripts)/restore.sh" --list | wc -l; }
# cloudflare_away, cloudflare_back: a visitor's request fails and everything else goes on.
cloudflare_away() { cp -p "$ROOT/tls/cloudflare.crt" /root/cloudflare.crt; cp /srv/world/certs/world.crt "$ROOT/tls/cloudflare.crt"; }
cloudflare_back() { cp -p /root/cloudflare.crt "$ROOT/tls/cloudflare.crt"; }
# header NAME: of the front page.
header() { asked cloudflare / -o /dev/null -D - | tr -d '\r' | sed -n "s/^$1: //Ip"; }
redis() { docker exec -e REDISCLI_AUTH="$(env_value "$ROOT/env/generated.env" REDIS_PASSWORD)" "$(container redis)" redis-cli --no-auth-warning --tls --cacert /certs/redis-ca.crt "$@"; }

# The people of askers.txt and learners.txt, and what the parts look through for them.
# where_is WORD: each column of each table that holds it, also as bytes.
where_is() {
  in_postgres psql --username alshimy --dbname alshimy --no-psqlrc --quiet --tuples-only --no-align --set ON_ERROR_STOP=1 --set "word=$1" <<'SQL'
SELECT format($$SELECT DISTINCT %L || '.' || held.key FROM %I.%I AS line, jsonb_each_text(to_jsonb(line)) AS held
  WHERE strpos(lower(held.value), lower(%L)) > 0 OR strpos(held.value, encode(convert_to(%L, 'UTF8'), 'hex')) > 0$$,
  tablename, schemaname, tablename, :'word', :'word')
FROM pg_tables WHERE schemaname NOT IN ('pg_catalog', 'information_schema')
\gexec
SQL
}
# only_in WORD PLACE…: the database holds the word there and nowhere else.
only_in() {
  local word="$1" held
  shift
  held="$(where_is "$word" | sort | xargs)"
  [ "$held" = "$*" ] || fail "the database holds $word in: ${held:-no place}. It may be in: ${*:-no place}"
}
# redis_holds: every key with everything in it.
redis_holds() {
  local key
  redis --scan | while read -r key; do
    echo "$key"
    case "$(redis TYPE "$key" </dev/null)" in
      string) redis GET "$key" </dev/null ;;
      hash) redis HGETALL "$key" </dev/null ;;
      list) redis LRANGE "$key" 0 -1 </dev/null ;;
      set) redis SMEMBERS "$key" </dev/null ;;
      zset) redis ZRANGE "$key" 0 -1 WITHSCORES </dev/null ;;
      stream) redis XRANGE "$key" - + </dev/null ;;
      none) ;;
      *) echo "NOT READ" ;;
    esac
  done
}
# nowhere_else WORD…: no program wrote one of the words into its log, no key of
# Redis has it, and the pages keep no copy with it.
nowhere_else() {
  local word words=()
  for word in "$@"; do words+=(-e "$word"); done
  sleep 2
  journalctl --no-pager >/srv/world/log/journal.log
  grep -q '"READY"' /srv/world/log/containers.log || fail "the logs of the containers are not there"
  if grep -hoiF "${words[@]}" /srv/world/log/containers.log /srv/world/log/scripts.log /srv/world/log/journal.log "$ROOT"/state/log/* | sort | uniq -c | grep .; then
    fail "a log has something of somebody"
  fi
  redis_holds >/tmp/held
  [ -s /tmp/held ] || fail "Redis holds nothing, so nothing was looked through"
  if grep -q '^NOT READ$' /tmp/held; then fail "Redis has a key that nobody reads here"; fi
  if grep -oiF "${words[@]}" /tmp/held | sort | uniq -c | grep .; then fail "Redis holds something of somebody"; fi
  if docker exec alshimy-web-1 grep -rlF "${words[@]}" /app; then fail "the pages keep a copy with something of somebody"; fi
}

# never_told WORD…: Redis was told none of them since the part began. It writes other letters than ours as bytes.
never_told() {
  local word
  [ "$(wc -l </tmp/redis-heard)" -gt 50 ] || fail "Redis was told almost nothing"
  for word in "$@"; do
    if grep -qiF -e "$word" -e "$(as_bytes "$word")" /tmp/redis-heard; then fail "Redis was told $word"; fi
  done
}
# as_bytes WORD: as redis-cli shows it, \xd9\x82 and so on.
as_bytes() { LC_ALL=C od -An -v -tx1 <<<"$1" | tr -d '\n' | sed -e 's| 0a$||' -e 's| |\\x|g'; }

# leaves ADDRESS HEADER…: a visitor who is gone when the answer has begun. He takes
# no byte of it, so also a short one is cut.
leaves() {
  local address="$1" headers=() header
  shift
  for header in "$@"; do headers+=(-H "$header"); done
  nghttp --null-out --window-bits=0 --timeout=2 --cert="$ROOT/tls/cloudflare.crt" --key="$ROOT/tls/cloudflare.key" \
    -H ':authority: alshimy.com' "${headers[@]}" "https://127.0.0.1$address" >/tmp/left 2>&1 || true
  grep -q Timeout /tmp/left || { cat /tmp/left && fail "nobody left in the middle of an answer"; }
}
# forgotten: until the worker knows nobody any more who asked and was answered long ago.
forgotten() {
  local waited=0
  until [ "$(sql alshimy 'SELECT count(*) FROM questions WHERE personal_deleted_at IS NULL')" = 0 ]; do
    [ "$waited" -lt 120 ] || fail "nobody was forgotten"
    sleep 2
    waited=$((waited + 2))
  done
}

# in_file FILE NAME VALUE
in_file() { sed -i "s|^$2=.*|$2=$3|" "$ROOT/env/$1.env"; }

git_() { git -C /root/work -c user.name=rehearsal -c user.email=rehearsal@example.test "$@"; }
# version_of NAME API-IMAGE WEB-IMAGE: one more commit on main, with its images in the registry.
version_of() {
  local commit
  git_ add --all
  git_ commit --quiet --allow-empty --message "$1"
  commit="$(git_ rev-parse HEAD)"
  docker tag "$2" "ghcr.io/owlah2025/alshimy-api:$commit"
  docker tag "$3" "ghcr.io/owlah2025/alshimy-web:$commit"
  docker push --quiet "ghcr.io/owlah2025/alshimy-api:$commit" >/dev/null
  docker push --quiet "ghcr.io/owlah2025/alshimy-web:$commit" >/dev/null
  docker image rm "ghcr.io/owlah2025/alshimy-api:$commit" "ghcr.io/owlah2025/alshimy-web:$commit" >/dev/null
  echo "$1=$commit" >>/root/commits
  printf -v "$1" %s "$commit"
}
# image NAME: standard input is its Dockerfile, /root/build what it can copy.
image() { docker build --quiet --tag "$1" --file - /root/build >/dev/null; }

case "${1:-}" in
  machine)
    mkdir -p "$KEYS" /root/.ssh /root/build
    ssh-keygen -q -t ed25519 -N '' -C '' -f "$KEYS/admin"
    ssh-keygen -q -t ed25519 -N '' -C '' -f "$KEYS/deploy"
    cp "$KEYS/admin.pub" /root/.ssh/authorized_keys
    git init --quiet --bare --initial-branch main /root/origin.git
    git init --quiet --initial-branch main /root/work
    cp -r "$SOURCE/." /root/work/
    git_ add --all
    git_ commit --quiet --message A
    git_ push --quiet /root/origin.git main
    export ALSHIMY_REPOSITORY=/root/origin.git
    setup=("$SOURCE/deploy/scripts/server-setup.sh" --admin person --deploy-key "$(cut -d ' ' -f 1,2 "$KEYS/deploy.pub")")
    "${setup[@]}"
    "${setup[@]}" >/tmp/second
    if grep -qE 'wrote|made|folder |installing|cloned' /tmp/second; then cat /tmp/second && fail "a second server-setup.sh changes something"; fi
    [ "$(ssh -q -o BatchMode=yes -o StrictHostKeyChecking=no -i "$KEYS/admin" person@127.0.0.1 sudo id -u)" = 0 ] || fail "the admin cannot sign in"
    if ssh -q -o BatchMode=yes -o StrictHostKeyChecking=no -i "$KEYS/admin" root@127.0.0.1 true; then fail "root can sign in"; fi
    for user in person deploy; do
      answer="$(ssh -o BatchMode=yes -o StrictHostKeyChecking=no -o PubkeyAuthentication=no "$user@127.0.0.1" true 2>&1 || true)"
      [[ "$answer" == *'Permission denied (publickey)'* ]] || fail "SSH offers $user something else than a key"
    done
    [ "$(ufw status | grep -cE '^(22|443)/tcp +ALLOW')" = 2 ] && [ "$(ufw status | grep -c ALLOW)" = 4 ] || fail "the firewall has other rules"
    seen "an empty Ubuntu is ready; a second run changed nothing; keys only, no root, 22 and 443"
    ;;

  world)
    # Docker Hub does not always answer, and that is not what is rehearsed.
    sed -n 's/^ *image: \([a-z/]*:\{0,1\}[^$ ]*@sha256:[0-9a-f]*\)$/\1/p' "$SOURCE/deploy/compose.yaml" "$SOURCE/deploy/test/world.compose.yaml" | sort -u >/tmp/images
    [ "$(wc -l </tmp/images)" -ge 5 ] || fail "the names of the images were not found"
    while read -r name; do
      for try in 1 2 3 4 5 6 7 8; do
        if docker image inspect "$name" >/dev/null 2>&1 || docker pull --quiet "$name" >/dev/null 2>&1; then break; fi
        [ "$try" -lt 8 ] || fail "$name cannot be fetched"
        sleep 5
      done
    done </tmp/images
    "$SOURCE/deploy/scripts/make-secrets.sh"
    find "$ROOT/env" "$ROOT/tls" -type f -exec sha256sum {} + >/tmp/sums
    "$SOURCE/deploy/scripts/make-secrets.sh" >/dev/null
    sha256sum --check --quiet /tmp/sums || fail "a second make-secrets.sh changes something"
    "$SOURCE/deploy/test/fill-env.sh" "$ROOT"
    # Staging: the rules of production, but Cloudflare's published test keys are allowed.
    sed -i -e 's|^APP_ENV=.*|APP_ENV=staging|' -e 's|^HUMAN_CHECK_SITE_KEY=.*|HUMAN_CHECK_SITE_KEY=1x00000000000000000000AA|' "$ROOT/env/app.env"
    echo 'EDGE_PURGE_ENDPOINT=https://purge.alshimy.test' >>"$ROOT/env/app.env"
    sed -i 's|^HUMAN_CHECK_SECRET_KEY=.*|HUMAN_CHECK_SECRET_KEY=1x0000000000000000000000000000000AA|' "$ROOT/env/providers.env"
    sed -i -e "s|^BACKUP_AGE_RECIPIENT=.*|BACKUP_AGE_RECIPIENT=$(sed -n 's/^# public key: //p' "$ROOT/env/backup.key")|" \
      -e 's|http://127.0.0.1:9|https://ping.alshimy.test|' "$ROOT/env/backup.env"
    cp "$SOURCE/deploy/compose.rehearsal.yaml" "$ROOT/compose.override.yaml"
    "$SOURCE/deploy/test/world.sh"
    install -m 644 "$SOURCE/deploy/test/keep-logs.service" /etc/systemd/system/keep-logs.service
    systemctl daemon-reload
    systemctl enable --quiet --now keep-logs
    sleep 3
    systemctl is-active --quiet keep-logs || fail "the logs are not kept"

    newest="$(docker run --rm rehearsal/next alshimy-migrate max-version)"
    next="$(printf '%04d' "$newest")"
    # The database's version with this code, and with one change more.
    echo "SCHEMA=$((newest - 1)) NEXT_SCHEMA=$newest" >>/root/commits
    # Healthy settings, but it never answers.
    cat >/root/build/mute.sh <<'MUTE'
#!/bin/sh
case "$*" in *-check-config*) exec alshimy-api-real "$@" ;; esac
exec sleep 100000
MUTE
    chmod 755 /root/build/mute.sh
    printf 'CREATE TABLE rehearsal_notes (id int);\nSELECT pg_sleep(4);\nINSERT INTO rehearsal_notes VALUES (1);\n' >/root/build/good.sql
    printf 'CREATE TABLE rehearsal_notes (id int);\nINSERT INTO there_is_no_such_table VALUES (1);\n' >/root/build/bad.sql
    image rehearsal/mute <<<$'FROM rehearsal/api\nUSER root\nRUN mv /usr/local/bin/alshimy-api /usr/local/bin/alshimy-api-real\nCOPY mute.sh /usr/local/bin/alshimy-api\nUSER alshimy'
    image rehearsal/good <<<$'FROM rehearsal/next\nCOPY good.sql internal/db/migrations/'"${next}_rehearsal.up.sql"
    image rehearsal/bad <<<$'FROM rehearsal/next\nCOPY bad.sql internal/db/migrations/'"${next}_rehearsal.up.sql"
    image rehearsal/good-mute <<<$'FROM rehearsal/good\nUSER root\nRUN mv /usr/local/bin/alshimy-api /usr/local/bin/alshimy-api-real\nCOPY mute.sh /usr/local/bin/alshimy-api\nUSER alshimy'
    version_of A rehearsal/api rehearsal/web
    version_of B rehearsal/api rehearsal/web
    version_of MUTE rehearsal/mute rehearsal/web
    version_of GOOD rehearsal/good rehearsal/web
    version_of GOODMUTE rehearsal/good-mute rehearsal/web
    version_of BAD rehearsal/bad rehearsal/web
    # The same Redis under another name counts as another image.
    sed -i 's|image: redis:[^@]*@|image: redis:7-alpine@|' /root/work/deploy/compose.yaml
    version_of REDIS rehearsal/api rehearsal/web
    git_ checkout --quiet -- . && git_ checkout --quiet "$B" -- deploy
    # Caddy lets the checks through and no visitor.
    sed -i 's|^\troute {$|\t@visitor vars {tls_client_subject} "CN=alshimy-cloudflare"\n&\n\t\trespond @visitor 500|' /root/work/deploy/caddy/Caddyfile
    version_of CLOSED rehearsal/api rehearsal/web
    git_ push --quiet /root/origin.git main
    git_ checkout --quiet -b elsewhere
    version_of STRANGER rehearsal/api rehearsal/web
    git_ push --quiet /root/origin.git elsewhere
    git_ checkout --quiet main
    printf 'REHEARSAL_EMAIL=first@example.test\nREHEARSAL_FIRST_PASSWORD=%s\nREHEARSAL_PASSWORD=%s\n' "first-$(openssl rand -hex 12)" "second-$(openssl rand -hex 12)" >/root/passwords
    chmod 600 /root/passwords
    seen "secrets, the outside world and nine versions are there; a second make-secrets.sh changed nothing"
    ;;

  install)
    ends 2 "$SOURCE/deploy/scripts/release.sh" "$A"
    git -C "$ROOT/repo" fetch --quiet origin
    ends 0 "$SOURCE/deploy/scripts/release.sh" --install "$A"
    runs "$A"
    page_is off
    no_release
    [ "$(last result)" = live ] || fail "history has no live line"
    ends 2 "$(scripts)/release.sh" --install "$A"
    [ "$(docker ps --format '{{.Names}} {{.Ports}}' | grep alshimy- | grep -c -- '->')" = 1 ] || fail "not exactly one service has a port"
    docker exec -i alshimy-worker-1 env -i PATH=/usr/bin:/bin sh -s <"$SOURCE/deploy/test/look-for-keys.sh" >/tmp/said 2>&1 \
      || { sed 's/^/    | /' /tmp/said && fail "a program in the worker's container can read its keys, or nobody looked"; }
    seen "an empty folder became a site; it cannot be installed a second time; $(cut -d : -f 2- /tmp/said | xargs)"
    ;;

  admin)
    # shellcheck source=/dev/null
    . /root/passwords
    make() { printf '%s\nالمدير الأول\n%s\n%s\n' "$REHEARSAL_EMAIL" "$REHEARSAL_FIRST_PASSWORD" "$REHEARSAL_FIRST_PASSWORD" | "$(scripts)/first-admin.sh"; }
    # While it runs, its password must be in no list of processes and in no list of containers.
    : >/tmp/lists
    (for _ in $(seq 1 40); do { ps -eww -o args; docker ps --all --no-trunc; } >>/tmp/lists 2>/dev/null; sleep 0.2; done) &
    watcher=$!
    make >/tmp/said 2>&1 || { cat /tmp/said; fail "first-admin.sh ended with an error"; }
    said "created Administrator"
    wait "$watcher"
    grep -q alshimy-bootstrap-admin /tmp/lists || fail "the lists were taken at the wrong time"
    make >/tmp/said 2>&1 || fail "a second first-admin.sh ended with an error"
    said "already completed"
    [ "$(sql alshimy 'SELECT count(*) FROM accounts')" = 1 ] || fail "there is not exactly one account"
    if grep -qF "$REHEARSAL_FIRST_PASSWORD" /tmp/lists /tmp/said /srv/world/log/*.log /root/.bash_history 2>/dev/null; then fail "the password can be read somewhere"; fi
    seen "one admin, a second run changes nothing, the password is in no list, no log and no history"
    ;;

  first-students)
    # The release that brings accounts and exams (007), over a database from before it. An account that never proved its
    # address is emptied by it, and nobody else notices.
    [ "$(current)" = "$A" ] || fail "this part starts with A"
    down="$SOURCE/backend/internal/db/migrations/0007_accounts_exams.down.sql"
    { cat "$down" && echo 'UPDATE schema_migrations SET version = 6;'; } \
      | in_postgres psql --username alshimy --dbname alshimy --no-psqlrc --quiet --single-transaction --set ON_ERROR_STOP=1 >/tmp/said 2>&1 \
      || { cat /tmp/said && fail "the database does not go back to 0006"; }
    before="SELECT md5(string_agg(concat_ws(' ', id, email, role, status, display_name, revision, updated_at), ',' ORDER BY id)) FROM accounts WHERE role = 'ADMIN'"
    admins="$(sql alshimy "$before")"
    sql alshimy "INSERT INTO accounts (normalized_email, email, role, status, display_name)
      VALUES ('waits-since-0006@example.com', 'Waits-since-0006@example.com', 'STUDENT', 'PENDING_VERIFICATION', 'منتظر قبلالاختبارات سليم')"
    ends 0 "$(scripts)/release.sh" "$B"
    runs "$B"
    page_is off
    [ "$(version)" = "$SCHEMA" ] || fail "the database has version $(version)"
    [ -n "$(last backup)" ] || fail "no backup was made before the change"
    [ "$(sql alshimy "$before")" = "$admins" ] || fail "an admin is not as before"
    [ "$(sql alshimy "SELECT count(*) FROM accounts WHERE status = 'DELETED' AND email = 'deleted-' || id || '@account.invalid'")" = 1 ] || fail "the account that waited is not empty"
    only_in waits-since-0006
    only_in قبلالاختبارات
    # Nothing of this stays for the parts that count accounts.
    sql alshimy "DELETE FROM accounts WHERE status = 'DELETED'"
    ends 0 "$(scripts)/release.sh" "$A"
    runs "$A"
    seen "from version 6 of the database with a backup; the account that never proved its address is empty, the admin as before"
    ;;

  upload)
    store=https://made-up-account.r2.cloudflarestorage.com/alshimy-private/x
    allowed() { curl -s -X OPTIONS -o /dev/null -D - -H "Origin: $1" -H 'Access-Control-Request-Method: PUT' "$store" | grep -ci "^access-control-allow-origin: $1" || true; }
    [ "$(allowed https://alshimy.com)" = 1 ] || fail "the site may not upload"
    [ "$(allowed https://another.example)" = 0 ] || fail "another site may upload"
    [ "$(sql alshimy "SELECT count(*) FROM media_assets")" -ge 3 ] || fail "there are fewer than three files"
    seen "the site's page may upload and another site's page may not"
    ;;

  film)
    # The browser uploaded a film, and a visitor watched it.
    film="$(sql alshimy "SELECT v.public_key FROM items i JOIN media_asset_versions v ON v.id = i.video_asset_id WHERE i.state = 'published' AND v.state = 'READY'")"
    [ -n "$film" ] || fail "no published lesson has a film"
    for name in "$film" "${film%/*}/720p/playlist.m3u8" "${film%/*}/720p/s00000.ts"; do
      allowed() { curl -s -o /dev/null -D - -H "Origin: $1" "https://media.alshimy.com/$name" | grep -ci "^access-control-allow-origin: $1" || true; }
      [ "$(allowed https://alshimy.com)" = 1 ] || fail "the site's page may not read $name"
      [ "$(allowed https://another.example)" = 0 ] || fail "another site's page may read $name"
    done
    "$(scripts)/host-check.sh" >/tmp/said 2>&1 || fail "the check of the server ended with an error"
    if grep -qE '^media-(rules|storage)' /tmp/said; then fail "the check misses a rule or a film that is there"; fi
    seen "a film was uploaded, prepared and watched, and only the site's page may read its pieces"
    ;;

  youtube)
    # The browser imported a playlist and set the channel; its frames were answered there.
    [ "$(sql alshimy "SELECT count(*) FROM items i JOIN series s ON s.id = i.series_id WHERE s.sync_enabled AND i.state = 'published'")" = 24 ] \
      || fail "the playlist did not become 24 lessons"
    until [ "$(sql alshimy 'SELECT checked_at IS NOT NULL FROM youtube_live')" = t ]; do
      [ "${waited:=0}" -lt 180 ] || fail "nobody looked whether the channel is live"
      sleep 3
      waited=$((waited + 3))
    done
    imported="$(asked cloudflare /series | grep -oE '/series/[^"/<]+' | sort -u)"
    in_file providers YOUTUBE_API_KEY ''
    ends 0 "$(scripts)/release.sh" restart
    runs "$(current)"
    [ "$(asked cloudflare /series | grep -oE '/series/[^"/<]+' | sort -u)" = "$imported" ] || fail "without a key the site shows other series"
    in_file providers YOUTUBE_API_KEY made-up-youtube-key
    ends 0 "$(scripts)/release.sh" restart
    seen "a playlist became a series and the channel is looked at; without a key the site stays as it is"
    ;;

  question-before | accounts-before)
    # What Redis is told from here on. A key can be gone again before anybody looks.
    redis MONITOR >/tmp/redis-heard 2>&1 </dev/null &
    disown
    until grep -q rehearsal:heard /tmp/redis-heard; do
      [ "${waited:=0}" -lt 30 ] || fail "nobody hears what Redis is told"
      sleep 1
      waited=$((waited + 1))
      redis DEL rehearsal:heard >/dev/null
    done
    ;;

  question)
    # shellcheck source=askers.txt
    . "$SOURCE/deploy/test/askers.txt"
    docker exec "$(container redis)" pkill -f 'redis-cli.*MONITOR' || fail "Redis was not listened to until the end"
    # The site knows both now, and each word stands in its one place.
    only_in "${FIRST_EMAIL%@*}" questions.email
    only_in "${SECOND_EMAIL%@*}" questions.email
    only_in "$FIRST_NAME" questions.name
    only_in "$SECOND_NAME" questions.name
    only_in "$FIRST_CHAT" questions.telegram_chat_id
    only_in "$FIRST_WORD" questions.body
    only_in "$SECOND_WORD" questions.body
    # What the admin did stands in the audit log, each thing as often as he did it. A draft is begun only when it is saved before the answer goes out.
    did="$(sql alshimy "SELECT string_agg(action, ' ' ORDER BY action COLLATE \"C\") FROM audit_events WHERE module = 'QUESTIONS' AND action <> 'QUESTION_DRAFT_STARTED'")"
    [ "$did" = "QUESTION_ANSWERED QUESTION_ANSWERED QUESTION_ANSWER_CHANGED QUESTION_PUBLISHED QUESTION_PUBLISHED QUESTION_UNPUBLISHED" ] || fail "the audit log says that the admin did: ${did:-nothing}"

    # What went to the two of them, and to nobody else.
    telegram() { curl -s --max-time 25 --resolve "api.telegram.org:443:$(address)" https://api.telegram.org/do --data "$1"; }
    telegram "{\"do\":\"messages\",\"chat\":$FIRST_CHAT}" >/tmp/chat
    [ "$(jq '[.[] | select(.kind == "voice")] | length' /tmp/chat)" = 2 ] || { jq -c .[] /tmp/chat && fail "the recording did not come twice"; }
    jq -c '.email | fromjson' /srv/world/log/emails.log >/tmp/emails
    [ "$(jq -r '.to[]' /tmp/emails | grep -cxF "$SECOND_EMAIL")" = 1 ] || fail "not one email for whoever asked by email"
    [ "$(jq -r '.to[]' /tmp/emails | grep -cxF "$FIRST_EMAIL")" = 0 ] || fail "an email for whoever asked by Telegram"
    words=("${FIRST_EMAIL%@*}" "$FIRST_NAME" "$FIRST_WORD" "$FIRST_CHAT" "${SECOND_EMAIL%@*}" "$SECOND_NAME" "$SECOND_WORD")
    for word in "${words[@]}"; do
      if { jq -c 'del(.to)' /tmp/emails && cat /tmp/chat; } | grep -qiF "$word"; then fail "$word was sent to somebody"; fi
    done
    first="$(jq -r '[.[].button_url | strings][0] | split("/") | last' /tmp/chat)"
    second="$(jq -r --arg to "$SECOND_EMAIL" 'select(.to[0] == $to) | .text' /tmp/emails | grep -oE '/ask/track/[A-Za-z0-9_-]{43}' | head -n 1 | sed 's|.*/||')"
    [ "${#first}" = 43 ] && [ "${#second}" = 43 ] || fail "a message has no private link"
    only_in "$first"
    only_in "$second"

    # PostgreSQL shows a refused row to whoever sent it, and only the name of the rule to its log.
    refused="$(sql alshimy "UPDATE questions SET channel = 'nothing' WHERE telegram_chat_id IS NOT NULL" 2>&1 || true)"
    [[ "$refused" == *questions_channel_known* && "$refused" == *"$FIRST_NAME"* ]] || fail "no row was refused"
    for _ in 1 2 3 4 5; do if grep -q questions_channel_known /srv/world/log/containers.log; then break; fi; sleep 1; done
    grep -q questions_channel_known /srv/world/log/containers.log || fail "PostgreSQL's log says nothing about the refused row"
    # A line of Caddy names each request that was cut. These three have something of somebody.
    leaves /api/v1/question-track/voice "X-Tracking-Token: $first"
    leaves "/ask/track/$first"
    leaves "/search?q=$FIRST_WORD"
    for left in /api/v1/question-track/voice /ask/- '/search?-'; do
      cut_there() { grep -F 'aborting with incomplete response' /srv/world/log/containers.log | grep -qF "\"uri\":\"$left\""; }
      for _ in 1 2 3 4 5; do if cut_there; then break; fi; sleep 1; done
      cut_there || fail "Caddy's log says nothing about an answer of $left that was cut"
    done
    nowhere_else "${words[@]}" "$first" "$second"
    never_told "${words[@]}" "$first" "$second"

    # 181 days later the worker forgets who asked. It looks at once when it starts, and then every hour.
    docker stop alshimy-worker-1 >/dev/null
    sql alshimy "UPDATE questions SET finished_at = now() - interval '181 days'"
    ends 0 "$(scripts)/backup.sh"
    copy="$(jq -r .name "$STATE/last-backup.json")"
    docker start alshimy-worker-1 >/dev/null
    forgotten
    # A copy from before that knows them again, and only until the site is back.
    type_date "$copy" "$(scripts)/restore.sh" --name "$copy" --replace
    [ "$(sql alshimy 'SELECT count(*) FROM questions WHERE personal_deleted_at IS NULL')" = 2 ] || fail "the copy does not know who asked"
    ends 0 "$(scripts)/release.sh" restart
    page_is off
    forgotten
    for word in "${FIRST_EMAIL%@*}" "${SECOND_EMAIL%@*}" "$FIRST_NAME" "$SECOND_NAME" "$FIRST_CHAT"; do only_in "$word"; done
    only_in "$FIRST_WORD" questions.body
    only_in "$SECOND_WORD" questions.body
    for token in "$first" "$second"; do
      asked cloudflare /api/v1/question-track -H "X-Tracking-Token: $token" | jq -e '.status == "answered" and .answer != null' >/dev/null || fail "a private link does not open any more"
    done
    seen "each detail of two people who asked stood in one column, and in no log, message, key or copy; after 181 days in none, also when an older copy came back, and their links still open"
    ;;

  question-after)
    # shellcheck source=askers.txt
    . "$SOURCE/deploy/test/askers.txt"
    [ "$(sql alshimy 'SELECT count(*) FROM questions')" = 0 ] || fail "there is still a question"
    words=("${FIRST_EMAIL%@*}" "$FIRST_NAME" "$FIRST_WORD" "$FIRST_CHAT" "${SECOND_EMAIL%@*}" "$SECOND_NAME" "$SECOND_WORD")
    for word in "${words[@]}"; do only_in "$word"; done
    nowhere_else "${words[@]}"
    # The recordings: what everybody could hear goes within five minutes, the private ones with the next hourly look.
    docker restart alshimy-worker-1 >/dev/null
    recordings() { for folder in alshimy-media/answers alshimy-private/voice; do docker exec world-storage-1 mc ls --recursive "local/$folder/"; done; }
    until [ -z "$(recordings)" ]; do
      [ "${waited:=0}" -lt 300 ] || { recordings && fail "a recording is still there"; }
      sleep 5
      waited=$((waited + 5))
    done
    seen "two deleted questions left nothing, and their recordings are gone"
    ;;

  accounts)
    # shellcheck source=learners.txt
    . "$SOURCE/deploy/test/learners.txt"
    docker exec "$(container redis)" pkill -f 'redis-cli.*MONITOR' || fail "Redis was not listened to until the end"
    # The site knows the student now, and each word stands in its own place. Of the one who was an admin the audit log
    # keeps the address (research R5), and it is the only one that it has.
    only_in "${STUDENT_EMAIL%@*}" accounts.email accounts.normalized_email
    only_in "$STUDENT_NAME" accounts.display_name
    only_in "$STUDENT_CHAT" accounts.telegram_chat_id
    only_in "$STUDENT_ESSAY" attempt_answers.essay
    only_in "$STUDENT_PASSWORD"
    only_in "$FORMER_PASSWORD"
    only_in "$FORMER_NAME" accounts.display_name
    only_in "${FORMER_EMAIL%@*}" accounts.email accounts.normalized_email audit_events.metadata
    for word in "$EXAM_QUESTION" "$EXAM_EXPLANATION" "$EXAM_NOTE"; do only_in "$word" exam_versions.content; done

    # What went out: the code to each address, and the result to the one chat. Nothing in it says more than it must.
    curl -s --max-time 25 --resolve "api.telegram.org:443:$(address)" https://api.telegram.org/do --data "{\"do\":\"messages\",\"chat\":$STUDENT_CHAT}" >/tmp/chat
    [ "$(jq '[.[] | select(.kind == "text" and (.button_url // "" | endswith("/me")))] | length' /tmp/chat)" -ge 2 ] || { jq -c .[] /tmp/chat && fail "the results did not come"; }
    jq -c '.email | fromjson' /srv/world/log/emails.log >/tmp/emails
    for email in "$STUDENT_EMAIL" "$FORMER_EMAIL"; do grep -qxF "$email" <(jq -r '.to[]' /tmp/emails) || fail "no email for $email"; done
    marks=("${STUDENT_EMAIL%@*}" "$STUDENT_NAME" "$STUDENT_CHAT" "$STUDENT_ESSAY" "$STUDENT_PASSWORD" "${FORMER_EMAIL%@*}" "$FORMER_NAME" "$FORMER_PASSWORD" \
      "$EXAM_QUESTION" "$EXAM_EXPLANATION" "$EXAM_NOTE")
    { jq -c 'del(.to)' /tmp/emails && cat /tmp/chat; } >/tmp/sent
    for word in "${marks[@]}"; do
      if grep -qiF "$word" /tmp/sent; then fail "$word was sent to somebody"; fi
    done

    # PostgreSQL shows a refused row to whoever sent it, and only the name of the rule to its log.
    refused="$(sql alshimy "UPDATE attempt_answers SET choice = 'true' WHERE essay IS NOT NULL" 2>&1 || true)"
    [[ "$refused" == *attempt_answers_one_kind* && "$refused" == *"$STUDENT_ESSAY"* ]] || fail "no row was refused"
    refused="$(sql alshimy "UPDATE accounts SET telegram_linked_at = NULL WHERE telegram_chat_id IS NOT NULL" 2>&1 || true)"
    [[ "$refused" == *"$STUDENT_CHAT"* ]] || fail "no account was refused"
    for _ in 1 2 3 4 5; do if grep -q attempt_answers_one_kind /srv/world/log/containers.log; then break; fi; sleep 1; done
    grep -q attempt_answers_one_kind /srv/world/log/containers.log || fail "PostgreSQL's log says nothing about the refused row"
    nowhere_else "${marks[@]}"
    never_told "${marks[@]}"
    seen "a student learned, was examined and has the result, and only the tables that need it know who it is"
    ;;

  accounts-after)
    # shellcheck source=learners.txt
    . "$SOURCE/deploy/test/learners.txt"
    [ "$(sql alshimy "SELECT count(*) FROM accounts WHERE status = 'DELETED'")" = 2 ] || fail "not two accounts are deleted"
    for table in exam_attempts attempt_answers exam_notices listening_progress; do
      [ "$(sql alshimy "SELECT count(*) FROM $table")" = 0 ] || fail "$table still has something"
    done
    [ "$(sql alshimy "SELECT count(*) FROM password_credentials c JOIN accounts a ON a.id = c.account_id WHERE a.status = 'DELETED'")" = 0 ] || fail "a password is still there"
    gone=("${STUDENT_EMAIL%@*}" "$STUDENT_NAME" "$STUDENT_CHAT" "$STUDENT_ESSAY" "$STUDENT_PASSWORD" "$FORMER_NAME" "$FORMER_PASSWORD")
    for word in "${gone[@]}"; do only_in "$word"; done
    # «الخصوصية» says it: the address of whoever was ever an admin stays with who gave the rights and who took them.
    only_in "${FORMER_EMAIL%@*}" audit_events.metadata
    kept="$(sql alshimy "SELECT string_agg(DISTINCT action, ' ' ORDER BY action) FROM audit_events WHERE strpos(metadata::text, '$FORMER_EMAIL') > 0")"
    [ "$kept" = "ADMIN_ACTIVATED ADMIN_ADDED ADMIN_REMOVED" ] || fail "the address of a former admin stands in: ${kept:-nothing}"
    nowhere_else "${gone[@]}" "${FORMER_EMAIL%@*}"
    seen "two deleted accounts left nothing but the address of the one who was an admin, in the three lines about that"
    ;;

  exam-day)
    slug="$(sql alshimy "SELECT s.slug FROM exams e JOIN series s ON s.id = e.series_id WHERE e.published_at IS NOT NULL AND s.state = 'published' AND s.deleted_at IS NULL LIMIT 1")"
    [ -n "$slug" ] || fail "there is no open exam; the part accounts makes one"
    rm -rf /root/day && mkdir -m 777 /root/day
    # day ARGUMENT: the students are on another machine, and know the site by its name only.
    day() {
      docker run --rm --name exam-day --network world --add-host alshimy.com:10.88.0.10 --add-host phones.alshimy.test:10.88.0.10 --user 0:0 \
        --volume "$SOURCE/deploy/test/exam-day.mjs:/exam-day.mjs:ro" --volume /root/day:/day --volume /srv/world/certs/world-ca.crt:/ca.crt:ro \
        --env NODE_EXTRA_CA_CERTS=/ca.crt --env DAY=/day --env SLUG="$slug" --env SESSION_CSRF_KEY="$(env_value "$ROOT/env/generated.env" SESSION_CSRF_KEY)" \
        --entrypoint node rehearsal/web /exam-day.mjs "$1"
    }
    day people >/root/day/people.sql || fail "nobody could be made"
    in_postgres psql --username alshimy --dbname alshimy --no-psqlrc --quiet --single-transaction --set ON_ERROR_STOP=1 </root/day/people.sql
    running="SELECT count(*) FROM exam_attempts t JOIN accounts a ON a.id = t.account_id WHERE a.email LIKE 'exam-day-%' AND t.status = 'in_progress'"
    # The first day everybody is behind one address, the second each behind an address of their own.
    for where in one own; do
      rm -f /root/day/ended
      day "$where" >"/tmp/day-$where" 2>&1 &
      students=$!
      until [ -f /root/day/ended ]; do kill -0 "$students" 2>/dev/null || { cat "/tmp/day-$where"; fail "the day ended before the exam"; }; sleep 0.2; done
      # The end of those who do not hand in.
      sql alshimy "UPDATE exam_attempts SET deadline_at = now() WHERE status = 'in_progress' AND account_id IN (SELECT id FROM accounts WHERE email LIKE 'exam-day-%')"
      end="$(now_ms)"
      wait "$students" || { sed 's/^/    | /' "/tmp/day-$where"; fail "a day with 200 students ($where)"; }
      sed 's/^/    | /' "/tmp/day-$where"
      until [ "$(sql alshimy "$running")" = 0 ]; do
        [ $(($(now_ms) - end)) -lt 60000 ] || fail "$(sql alshimy "$running") attempts are not submitted a minute after their end"
        sleep 1
      done
      seen "$where: all submitted $((($(now_ms) - end) / 1000)) s after the end"
    done
    [ "$(sql alshimy "SELECT string_agg(submitted_by || ' ' || n, ', ' ORDER BY submitted_by) FROM (SELECT submitted_by, count(*) AS n FROM exam_attempts t JOIN accounts a ON a.id = t.account_id
      WHERE a.email LIKE 'exam-day-%' GROUP BY submitted_by) by_whom")" = "deadline 200, student 200" ] || fail "not 200 handed in and 200 handed in for them"
    [ "$(sql alshimy "SELECT count(*) FROM attempt_answers")" -gt 400 ] || fail "the answers are not there"
    sql alshimy "DELETE FROM exam_attempts WHERE account_id IN (SELECT id FROM accounts WHERE email LIKE 'exam-day-%')"
    rm -rf /root/day
    seen "200 students in one exam, twice, and nobody was refused"
    ;;

  edge)
    refused() { if curl -sk --max-time 5 -o /dev/null "$@"; then fail "a connection without the right certificate: $*"; fi; }
    refused --resolve alshimy.com:443:127.0.0.1 https://alshimy.com/
    refused https://127.0.0.1/
    openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=alshimy-release-check" -keyout /tmp/other.key -out /tmp/other.crt 2>/dev/null
    refused --resolve alshimy.com:443:127.0.0.1 --cert /tmp/other.crt --key /tmp/other.key https://alshimy.com/
    [ "$(status_of cloudflare /healthz)" = 404 ] || fail "/healthz is open"
    asked cloudflare /api/health | jq -e '[.. | strings | select(. == "failed")] | length == 0' >/dev/null || fail "/api/health is not well"

    # The API writes no address into its log, but it counts the searches of each one:
    # a visitor who claims another address every time still runs out, and a second
    # visitor on another machine does not.
    search='https://alshimy.com/api/v1/search?q=%D8%AF%D8%B1%D8%B3'
    limited=0
    for number in $(seq 1 60); do
      forged="203.0.113.$number"
      code="$(curl -s -o /dev/null -w '%{http_code}' -H "X-Forwarded-For: $forged" -H "X-Real-IP: $forged" -H "CF-Connecting-IP: $forged" \
        --resolve "alshimy.com:443:$(address)" "$search")"
      case "$code" in 200) ;; 429) limited="$number" && break ;; *) fail "search answers $code" ;; esac
    done
    [ "$limited" -gt 1 ] || fail "60 searches with forged headers were not too many, so the API believes the headers"
    docker run --rm --network world --add-host alshimy.com:10.88.0.10 "$(docker inspect --format '{{.Config.Image}}' alshimy-caddy-1)" \
      wget -q -O /dev/null --no-check-certificate "$search" || fail "another visitor has no budget of his own"
    [ "$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --resolve "www.alshimy.com:443:$(address)" 'https://www.alshimy.com/series?x=1')" = '301 https://alshimy.com/series?x=1' ] \
      || fail "www does not lead to the site"
    asked cloudflare / -o /dev/null -D /tmp/headers
    while read -r header; do grep -qi "^$header" /tmp/headers || { cat /tmp/headers; fail "no header $header"; }; done <<'HEADERS'
strict-transport-security: max-age=86400
x-content-type-options: nosniff
referrer-policy: strict-origin-when-cross-origin
permissions-policy: camera=(), microphone=(self), geolocation=(), payment=()
content-security-policy: frame-ancestors 'none'; base-uri 'self'; object-src 'none'; form-action 'self'; frame-src https://www.youtube-nocookie.com https://www.facebook.com https://challenges.cloudflare.com
x-robots-tag: noindex, nofollow
HEADERS
    if grep -qiE '^(server|x-powered-by|via):' /tmp/headers; then fail "a header names a program"; fi
    # An admin who records an answer came to that page from another one of ours, and a page keeps what the first one said.
    for path in /admin /ask/track/rehearsal; do
      [ "$(asked cloudflare "$path" -o /dev/null -D - | tr -d '\r' | grep -i '^permissions-policy:' | tr '[:upper:]' '[:lower:]')" = "permissions-policy: camera=(), microphone=(self), geolocation=(), payment=()" ] \
        || fail "$path says something else about the microphone"
    done
    # A private link of somebody who asked the sheikh, right or wrong.
    asked cloudflare /ask/track/rehearsal -o /dev/null -D - | tr -d '\r' >/tmp/headers
    while read -r header; do
      [ "$(grep -i "^${header%%:*}:" /tmp/headers | tr '[:upper:]' '[:lower:]')" = "$header" ] || { cat /tmp/headers; fail "a private page has not the one header $header"; }
    done <<'HEADERS'
referrer-policy: no-referrer
x-robots-tag: noindex, nofollow
cache-control: private, no-store
HEADERS
    # Nothing that Cloudflare could keep by mistake.
    for path in / /series /about /auth/login /me /api/v1/home /api/v1/session/bootstrap; do
      asked cloudflare "$path" -o /dev/null -D - | grep -i '^cache-control:' | grep -qiE 'no-store|private' || fail "$path could be stored: $(asked cloudflare "$path" -o /dev/null -D - | grep -i '^cache-control')"
    done
    seen "no connection without the certificate; www; the headers of contracts/edge.md; no page can be stored"
    ;;

  release)
    [ "$(current)" = "$A" ] || fail "this part starts with A"
    watch
    ends 0 "$(scripts)/release.sh" "$B"
    took=$((($(now_ms) - begun) / 1000))
    watched
    runs "$B"
    no_release
    [ "$gap" -le 5000 ] || fail "a visitor waited $gap ms"
    [ "$took" -lt 600 ] || fail "it took $took seconds"
    seen "from A to B in $took s; the longest wait of a visitor was $gap ms"
    ;;

  broken)
    base
    watch
    ends 1 "$(scripts)/release.sh" "$MUTE"
    watched
    runs "$B"
    page_is off
    no_release
    [ "$(last result)" = returned ] || fail "history says $(last result)"
    [ "$gap" -le 180000 ] || fail "nobody could read the site for $gap ms"
    seen "the version before is back; the site was away for $((gap / 1000)) s"
    ;;

  rollback)
    ends 0 "$(scripts)/release.sh" "$A"
    ends 0 "$(scripts)/release.sh" "$B"
    ends 0 "$(scripts)/release.sh" --rollback
    runs "$A"
    [ "$(last result)" = rolled_back ] || fail "history says $(last result)"
    ends 2 "$(scripts)/release.sh" --rollback
    runs "$A"
    seen "from B back to A; a second rollback has nowhere to go"
    ;;

  gate)
    base
    "$SOURCE/deploy/test/gate_test.sh" "$KEYS/deploy" "$A" "$STRANGER"
    github status >/tmp/said || fail "status ended with an error"
    said "runs: $B"
    github "release $A" >/tmp/said 2>&1 || { cat /tmp/said && fail "GitHub cannot release"; }
    runs "$A"
    github rollback >/tmp/said 2>&1 || { cat /tmp/said && fail "GitHub cannot roll back"; }
    runs "$B"
    # The connection is cut, the release goes on.
    timeout 4 ssh -q -o BatchMode=yes -o StrictHostKeyChecking=no -i "$KEYS/deploy" deploy@127.0.0.1 "release $A" >/dev/null 2>&1 </dev/null || true
    for _ in $(seq 1 100); do if [ "$(current)" = "$A" ] && [ ! -f "$RELEASE" ]; then break; fi; sleep 1; done
    runs "$A"
    seen "no other word than the three does anything; release, rollback and status work; a cut connection stops no release"
    ;;

  settings)
    base
    cp -pr "$ROOT/env" /root/env-before
    in_file app SITE_LISTED yes
    in_file app HSTS_MAX_AGE 31536000
    watch
    ends 0 "$(scripts)/release.sh" restart
    watched
    [ -z "$(header x-robots-tag)" ] || fail "the site is still hidden from search engines"
    [ "$(header strict-transport-security)" = "max-age=31536000" ] || fail "HSTS is $(header strict-transport-security)"
    cp -p /root/env-before/app.env "$ROOT/env/app.env"
    ends 0 "$(scripts)/release.sh" restart
    [ "$(header x-robots-tag)" = "noindex, nofollow" ] || fail "the site is not hidden again"

    before="$(docker ps --quiet | sort | md5sum)"
    in_file app APP_ENV nonsense
    ends 2 "$(scripts)/release.sh" restart
    [ "$(docker ps --quiet | sort | md5sum)" = "$before" ] || fail "a refused value changed a container"
    cp -p /root/env-before/app.env "$ROOT/env/app.env"

    # Only a connection shows that this password is wrong.
    right="$(env_value "$ROOT/env/generated.env" POSTGRES_PASSWORD)"
    sed -i "/^DATABASE_URL=/s|$right|wrong$right|" "$ROOT/env/generated.env"
    cmp -s /root/env-before/generated.env "$ROOT/env/generated.env" && fail "the password was not changed"
    ends 1 "$(scripts)/release.sh" restart
    cmp -s /root/env-before/generated.env "$ROOT/env/generated.env" || fail "the good file is not back"
    [ -f "$ROOT/env/generated.env.rejected" ] || fail "the edited file is gone"
    rm -r "$ROOT/env/generated.env.rejected" /root/env-before
    runs "$B"
    seen "changed settings are live after a wait of $gap ms at most; a refused one changes nothing; a wrong password is taken back"
    ;;

  data-image)
    base
    redis RPUSH rehearsal:queue one two >/dev/null
    before="$(container redis)"
    ends 0 "$(scripts)/release.sh" "$REDIS"
    [ "$(container redis)" != "$before" ] || fail "Redis was not replaced"
    [ "$(redis LLEN rehearsal:queue)" = 2 ] || fail "the queue is gone"
    [ -n "$(last backup)" ] || fail "no backup was made"
    ends 0 "$(scripts)/release.sh" --rollback
    [ "$(redis LLEN rehearsal:queue)" = 2 ] || fail "the queue is gone after the rollback"
    redis DEL rehearsal:queue >/dev/null
    runs "$B"
    seen "another image of Redis: a new container, a backup first, the queue is still there"
    ;;

  migrate)
    base
    # A server from before the questions has no keys for them. The release says so and changes nothing, and what
    # make-secrets.sh adds changes nothing else.
    grep -E '^(QUESTION_KEY|TELEGRAM_WEBHOOK_SECRET)=' "$ROOT/env/generated.env" >/root/keys-before
    sed -i -E '/^(QUESTION_KEY|TELEGRAM_WEBHOOK_SECRET)=/d' "$ROOT/env/generated.env"
    old="$(sort "$ROOT/env/generated.env" | sha256sum)"
    ends 2 "$(scripts)/release.sh" "$GOOD"
    said "QUESTION_KEY has no value"
    runs "$B"
    no_release
    "$(scripts)/make-secrets.sh" >/dev/null
    [ "$(grep -vE '^(QUESTION_KEY|TELEGRAM_WEBHOOK_SECRET)=' "$ROOT/env/generated.env" | sort | sha256sum)" = "$old" ] || fail "make-secrets.sh changed another value"
    # Somebody is in an exam and somebody waits for the code of a sign-up (007). The exam ends while the site is away.
    exam=00000000-0000-4000-8000-0000000000e1
    sql alshimy "INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at)
        VALUES ('$exam', 'in-an-exam@example.com', 'in-an-exam@example.com', 'STUDENT', 'ACTIVE', 'طالب تجريبي سليم', now());
      INSERT INTO exams (id, duration_min, max_attempts, draft, created_by, updated_by) VALUES ('$exam', 60, 1, '{}', '$exam', '$exam');
      INSERT INTO exam_versions (id, exam_id, number, series_title, content, questions, essays, points, essay_points, created_by) VALUES ('$exam', '$exam', 1,
        'سلسلة تجريبية', '{\"questions\": [{\"id\": \"$exam\", \"kind\": \"true_false\", \"text\": \"سؤال تجريبي 1\", \"right\": \"true\", \"explanation\": null}]}', 1, 0, 1, 0, '$exam');
      INSERT INTO exam_attempts (id, exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order, saved_seq, saved_at)
        VALUES ('$exam', '$exam', '$exam', '$exam', now(), now() + interval '15 seconds', 60, '[{\"id\": \"$exam\"}]', 1, now());
      INSERT INTO attempt_answers (attempt_id, question_id, choice) VALUES ('$exam', '$exam', 'true');
      INSERT INTO email_codes (id, purpose, address_key, normalized_email, email, full_name, password_hash, code_digest, sent_at, expires_at)
        VALUES ('$exam', 'signup', sha256('rehearsal'), 'waits@example.com', 'waits@example.com', 'منتظر تجريبي سليم', 'rehearsal', sha256('rehearsal'), now(), now() + interval '1 hour')"
    # examined: the worker hands in what was stored, and the sign-up can still be finished.
    examined() {
      local waited=0 want='graded deadline 1 t'
      until [ "$(sql alshimy "SELECT concat_ws(' ', status, submitted_by, auto_points, passed) FROM exam_attempts WHERE id = '$exam'")" = "$want" ]; do
        [ "$waited" -lt 90 ] || fail "the exam that ended during the release is: $(sql alshimy "SELECT concat_ws(' ', status, submitted_by, auto_points, passed) FROM exam_attempts WHERE id = '$exam'")"
        sleep 1
        waited=$((waited + 1))
      done
      [ "$(sql alshimy "SELECT count(*) FROM email_codes WHERE id = '$exam' AND used_at IS NULL")" = 1 ] || fail "the sign-up that waited is gone"
    }
    watch
    ends 0 "$(scripts)/release.sh" "$GOOD"
    watched
    runs "$GOOD"
    page_is off
    examined
    [ "$(version)" = "$NEXT_SCHEMA" ] || fail "the database has version $(version)"
    grep -q ' 503$' /tmp/watched || fail "a visitor never saw the maintenance page"
    copy="$(last backup)"
    ends 2 "$(scripts)/release.sh" --rollback
    said "--restore-backup $copy"
    code=0
    echo 2020-01-01 | "$(scripts)/release.sh" --rollback --restore-backup "$copy" >/tmp/said 2>&1 || code=$?
    [ "$code" = 2 ] && [ "$(version)" = "$NEXT_SCHEMA" ] || fail "another date was enough"
    undo
    runs "$B"
    page_is off
    [ "$(version)" = "$SCHEMA" ] || fail "after the undo the database has version $(version)"
    examined
    sql alshimy "DELETE FROM exam_attempts WHERE id = '$exam'; DELETE FROM exams WHERE id = '$exam'; DELETE FROM accounts WHERE id = '$exam'; DELETE FROM email_codes WHERE id = '$exam'"
    seen "two new keys, then a change of the database with a backup before it, away for $((gap / 1000)) s; an exam that ended meanwhile was handed in; its undo asks for the date"
    ;;

  migrate-broken | migrate-fails)
    base
    rows="$(counts alshimy)"
    if [ "$1" = migrate-broken ]; then ends 1 "$(scripts)/release.sh" "$GOODMUTE"; else ends 1 "$(scripts)/release.sh" "$BAD"; fi
    runs "$B"
    page_is off
    no_release
    [ "$(version)" = "$SCHEMA" ] || fail "the database has version $(version)"
    [ "$(sql alshimy "SELECT to_regclass('public.rehearsal_notes') IS NULL")" = t ] || fail "the change is still there"
    [ "$(counts alshimy)" = "$rows" ] || fail "the database has other rows than before"
    [ "$(last result)" = returned ] || fail "history says $(last result)"
    seen "the backup came back without a question, and the version before answers"
    ;;

  stopped)
    base
    for place in half_changed migrated; do
      for next in "$GOOD" --rollback; do
        stop_at "$place" "$GOOD"
        page_is on
        stopped_release || fail "nobody can see that this release stopped"
        copy="$(release_get backup)"
        number="$(copies)"
        ends 2 "$(scripts)/release.sh" restart
        ends 1 "$(scripts)/backup.sh"
        ends 0 "$(scripts)/release.sh" "$next"
        page_is off
        no_release
        [ "$(copies)" = "$number" ] || fail "a second backup was made"
        if [ "$next" = --rollback ]; then
          runs "$B"
          [ "$(version)" = "$SCHEMA" ] || fail "the database has version $(version)"
        else
          runs "$GOOD"
          [ "$(version)" = "$NEXT_SCHEMA" ] && [ "$(last backup)" = "$copy" ] || fail "version $(version), backup $(last backup)"
          undo
        fi
        base
      done
    done

    # Somebody took the page off: visitors may have written.
    stop_at migrated "$GOOD"
    rm "$PAGE"
    ends 2 "$(scripts)/release.sh" "$GOOD"
    said "needs the console"
    ends 2 "$(scripts)/release.sh" --rollback
    said "needs the console"
    [ "$(version)" = "$NEXT_SCHEMA" ] || fail "something was restored"
    touch "$PAGE"
    ends 0 "$(scripts)/release.sh" --rollback
    base

    # After the site was opened nothing is taken back.
    cloudflare_away
    stop_at opened "$GOOD"
    cloudflare_back
    sql alshimy 'INSERT INTO rehearsal_notes VALUES (2)'
    ends 2 "$(scripts)/release.sh" --rollback
    ends 0 "$(scripts)/release.sh" "$GOOD"
    runs "$GOOD"
    [ "$(sql alshimy 'SELECT count(*) FROM rehearsal_notes WHERE id = 2')" = 1 ] || fail "what a visitor wrote is gone"
    ends 2 "$(scripts)/release.sh" --rollback
    copy="$(jq -rs 'map(select(.commit == "'"$GOOD"'" and .backup != "")) | last | .backup' "$HISTORY_FILE")"
    type_date "$copy" "$(scripts)/release.sh" --rollback --restore-backup "$copy"
    base
    seen "six stopped releases, each ended well by the next command"
    ;;

  visitor)
    base
    cloudflare_away
    ends 3 "$(scripts)/release.sh" "$GOOD"
    page_is on
    [ "$(version)" = "$NEXT_SCHEMA" ] || fail "something was restored"
    cloudflare_back
    ends 0 "$(scripts)/release.sh" "$GOOD"
    runs "$GOOD"
    page_is off
    copy="$(jq -rs 'map(select(.backup != "")) | last | .backup' "$HISTORY_FILE")"
    type_date "$copy" "$(scripts)/release.sh" --rollback --restore-backup "$copy"
    base
    ends 1 "$(scripts)/release.sh" "$CLOSED"
    runs "$B"
    seen "only a visitor's request fails: after a change of the database nothing is taken back, without one the version before is"
    ;;

  backup)
    base
    rows="$(counts alshimy)"
    series() { asked cloudflare /series | grep -oE '/series/[^"/<]+' | sort -u; }
    shown="$(series)"
    # A database that does not take the note for the panel has a backup all the same.
    sql alshimy 'ALTER TABLE service_checks RENAME TO service_checks_away'
    ends 0 "$(scripts)/backup.sh"
    sql alshimy 'ALTER TABLE service_checks_away RENAME TO service_checks'
    said "was not told"
    ends 0 "$(scripts)/backup.sh"
    copy="$(jq -r .name "$STATE/last-backup.json")"
    noted="$(sql alshimy "SELECT detail->>'name' FROM service_checks WHERE name = 'backup' AND ok AND checked_at > now() - interval '5 minutes'")"
    [ "$noted" = "$copy" ] || fail "the panel knows of the backup \"$noted\", and the newest is $copy"
    ends 0 "$(scripts)/restore.sh" --list
    said "$copy"
    for ending in dump json; do
      file="$ROOT/backups/$(basename "$copy").$ending.age"
      head -c 21 "$file" | grep -q '^age-encryption.org/v1' || fail "$file is not encrypted"
      age-keygen 2>/dev/null >/tmp/stranger.key
      if age --decrypt --identity /tmp/stranger.key "$file" >/dev/null 2>&1; then fail "a stranger can read the copy"; fi
    done
    ends 2 "$(scripts)/restore.sh" --newest
    said "holds accounts"
    rm "$ROOT/backups/"*.age
    sql postgres 'DROP DATABASE alshimy WITH (FORCE)'
    sql postgres 'CREATE DATABASE alshimy'
    begun=$SECONDS
    ends 0 "$(scripts)/restore.sh" --newest
    page_is on
    ends 0 "$(scripts)/release.sh" restart
    page_is off
    [ "$(counts alshimy)" = "$rows" ] || fail "the database has other rows than before"
    [ "$(series)" = "$shown" ] || fail "the site shows other series than before"
    seen "the database was deleted and is back from the bucket, $((SECONDS - begun)) s with the start of the site"

    # A database that gives no answer is not an empty one.
    sql postgres 'ALTER DATABASE alshimy WITH ALLOW_CONNECTIONS false'
    ends 2 "$(scripts)/restore.sh" --newest
    said "does not say whether it holds accounts"
    page_is off
    # The way out, with the commands of RUNBOOK.md: it is put aside, not deleted.
    touch "$ROOT/state/page/maintenance" && docker stop alshimy-api-1 alshimy-worker-1 >/dev/null
    docker exec alshimy-postgres-1 psql -U alshimy -d postgres -v ON_ERROR_STOP=1 \
      -c 'ALTER DATABASE alshimy RENAME TO alshimy_damaged' -c 'CREATE DATABASE alshimy'
    ends 0 "$(scripts)/restore.sh" --newest
    page_is on
    ends 0 "$(scripts)/release.sh" "$(basename "$(readlink "$ROOT/releases/current")")"
    page_is off
    [ "$(counts alshimy)" = "$rows" ] || fail "the database has other rows than before"
    [ "$(series)" = "$shown" ] || fail "the site shows other series than before"
    sql postgres 'ALTER DATABASE alshimy_damaged WITH ALLOW_CONNECTIONS true'
    [ "$(counts alshimy_damaged)" = "$rows" ] || fail "the database that was put aside lost rows"
    sql postgres 'DROP DATABASE alshimy_damaged'

    # A copy that is older than the version that runs: the command that
    # restore.sh ends with brings the database up to it, and a restart does not.
    # What it replaces is many times larger, and the next backup is not taken for a damaged one.
    ends 0 "$(scripts)/release.sh" "$GOOD"
    sql alshimy 'CREATE TABLE rehearsal_filler AS SELECT gen_random_uuid() AS id FROM generate_series(1, 300000)'
    type_date "$copy" "$(scripts)/restore.sh" --name "$copy" --replace
    read -ra again <<<"$(tail -n 1 /tmp/said)"
    page_is on
    [ "$(version)" = "$SCHEMA" ] || fail "the database has version $(version)"
    ends 2 "$(scripts)/release.sh" restart
    said "release.sh $GOOD"
    ends 0 "${again[@]}"
    runs "$GOOD"
    page_is off
    [ "$(version)" = "$NEXT_SCHEMA" ] || fail "the database has version $(version)"
    [ "$(series)" = "$shown" ] || fail "the site shows other series than before"
    undo
    base
    seen "a database without an answer was left alone, then put aside; an older copy came back under a newer version"
    ;;

  restore-test)
    base
    ends 0 "$(scripts)/backup.sh"
    good="$(jq -r .name "$STATE/last-backup.json")"
    ends 0 "$(scripts)/restore-test.sh"
    # A copy whose numbers were written down before somebody emptied a table.
    bad="$(date -u -d '1 minute' +%Y-%m-%dT%H%M%SZ)"
    sql postgres 'CREATE DATABASE emptied'
    in_postgres sh -c 'pg_dump --username alshimy --format=custom alshimy | pg_restore --username alshimy --dbname emptied'
    sql emptied 'TRUNCATE accounts CASCADE'
    in_postgres pg_dump --username alshimy --format=custom emptied >/tmp/dump
    sql postgres 'DROP DATABASE emptied'
    age --decrypt --identity "$ROOT/env/backup.key" "$ROOT/backups/$(basename "$good").json.age" \
      | jq --arg sha "$(sha256sum /tmp/dump | cut -d ' ' -f 1)" '.sha256 = $sha' >/tmp/json
    for ending in dump json; do
      age --encrypt --recipient "$(env_value "$ROOT/env/backup.env" BACKUP_AGE_RECIPIENT)" --output "/tmp/$ending.age" "/tmp/$ending"
      bucket copyto "/tmp/$ending.age" "backup:$(bucket_name)/daily/$bad.$ending.age"
    done
    rm /tmp/dump /tmp/json
    ends 1 "$(scripts)/restore-test.sh"
    said "failed: counting its rows"
    for ending in dump json; do bucket deletefile "backup:$(bucket_name)/daily/$bad.$ending.age"; done
    [ -z "$(docker ps --all --quiet --filter name=alshimy-restore-test)" ] || fail "its database is still there"
    [ -z "$(find "$ROOT/backups" -mindepth 1 -name '.*')" ] || fail "an open copy is still on the disk"
    grep -q '"/restore/fail"' /srv/world/log/world.log || fail "the monitor was not told"
    runs "$B"
    [ "$(systemctl list-timers --all 'alshimy-*' --no-legend | wc -l)" = 3 ] || fail "there are not three timers"
    systemctl start alshimy-host-check || fail "the timer's service does not start"
    seen "the newest copy can be opened; one with an emptied table is found out; nothing of it stays"
    ;;

  faults)
    base
    [ -f "$STATE/last-backup.json" ] || ends 0 "$(scripts)/backup.sh"
    "$SOURCE/deploy/test/faults.sh"
    runs "$B"
    seen "each line of host-check.sh was caused once and named alone"
    ;;

  logs)
    # shellcheck source=/dev/null
    . /root/passwords
    journalctl --no-pager >/srv/world/log/journal.log
    logs=(/srv/world/log/containers.log /srv/world/log/scripts.log /srv/world/log/journal.log "$ROOT"/state/log/*)
    grep -q '"READY"' /srv/world/log/containers.log || fail "the logs of the containers are not there"
    : >/tmp/secrets
    for name in POSTGRES_PASSWORD DATABASE_URL REDIS_PASSWORD SESSION_CSRF_KEY ANONYMOUS_COOKIE_SIGNING_KEY ANONYMOUS_CSRF_KEY IDENTITY_OTP_PEPPER \
      ADMISSION_LIMITER_HMAC_KEY OUTBOX_PROTECTED_PAYLOAD_KEY QUESTION_KEY TELEGRAM_WEBHOOK_SECRET; do
      echo "$name $(env_value "$ROOT/env/generated.env" "$name")" >>/tmp/secrets
    done
    for name in S3_SECRET_KEY EMAIL_API_KEY HUMAN_CHECK_SECRET_KEY CLOUDFLARE_PURGE_TOKEN YOUTUBE_API_KEY TELEGRAM_BOT_TOKEN; do echo "$name $(env_value "$ROOT/env/providers.env" "$name")" >>/tmp/secrets; done
    # The part migrate made new ones of these.
    if [ -f /root/keys-before ]; then sed 's/=/-before /' /root/keys-before >>/tmp/secrets; fi
    echo "BACKUP_SECRET_KEY $(env_value "$ROOT/env/backup.env" BACKUP_SECRET_KEY)" >>/tmp/secrets
    echo "backup.key $(grep '^AGE-SECRET-KEY' "$ROOT/env/backup.key")" >>/tmp/secrets
    echo "first-password $REHEARSAL_FIRST_PASSWORD" >>/tmp/secrets
    echo "second-password $REHEARSAL_PASSWORD" >>/tmp/secrets
    while read -r name value; do
      [ "${#value}" -ge 12 ] || fail "$name is too short to be looked for"
      if cat "${logs[@]}" | grep -qF -- "$value"; then fail "$name is in a log"; fi
    done </tmp/secrets
    rm /tmp/secrets
    # Cookies, signed addresses, codes and tokens of the visitors.
    if cat "${logs[@]}" | grep -E '__Host-[a-z_]+=[A-Za-z0-9]|X-Amz-Signature=|"(code|token|password|authorization)":"[^"]+"|BEGIN [A-Z ]*PRIVATE KEY' | head -n 3 | grep .; then fail "something of a visitor is in a log"; fi
    seen "$(cat "${logs[@]}" | wc -l) lines of logs without a password, key, cookie or code of this run"
    ;;

  *)
    echo "rehearsal-server: unknown part: ${1:-}" >&2
    exit 2
    ;;
esac
