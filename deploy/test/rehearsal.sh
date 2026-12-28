#!/usr/bin/env bash
#
# rehearsal.sh — the whole life of the server on this machine
# (specs/009-deployment/quickstart.md, A5): an empty Ubuntu becomes the site, and
# then everything that can happen to it happens.
#
#   rehearsal.sh [--part NAME]… [--keep] [--api IMAGE --web IMAGE]
#
# The server is one container with a Docker of its own, so nothing of this
# machine is touched and nothing is left, unless --keep says so. The parts and
# what each must show are in rehearsal-server.sh, which runs inside.

set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/../.." && pwd)"
SERVER=alshimy-rehearsal
PLAYWRIGHT="${REHEARSAL_PLAYWRIGHT:-mcr.microsoft.com/playwright:v1.62.0-noble}"
ALL="install admin first-students sign-in upload film youtube question accounts exam-day crawl edge release broken rollback gate settings data-image migrate migrate-broken migrate-fails stopped visitor backup restore-test faults logs"

parts=() keep=no api="" web=""
while [ $# -gt 0 ]; do
  case "$1" in
    --part) parts+=("$2") && shift ;;
    --keep) keep=yes ;;
    --api) api="$2" && shift ;;
    --web) web="$2" && shift ;;
    *) echo "rehearsal: unknown: $1" >&2 && exit 2 ;;
  esac
  shift
done
if [ "${#parts[@]}" -eq 0 ]; then read -ra parts <<<"$ALL"; fi

# Pictures and traces of a browser part that failed. A CI job keeps them. Playwright
# empties its folder when it starts, so each part has its own.
RESULTS="${REHEARSAL_RESULTS:-}"
say() { printf '\n== %s\n' "$1"; }
WORK="$(mktemp -d "$REPO/.rehearsal.XXXXXX")"
[ -n "$RESULTS" ] || RESULTS="$WORK/results"
mkdir -p "$RESULTS"
# shellcheck disable=SC2329 # The trap calls it.
ended() {
  rm -rf "$WORK"
  if [ "$keep" = no ]; then
    docker rm --force "$SERVER" >/dev/null 2>&1 || true
    docker volume rm "$SERVER-docker" "$SERVER-containerd" >/dev/null 2>&1 || true
  else
    echo "the server is still there: docker exec -it $SERVER bash; docker rm -f $SERVER ends it"
  fi
}
trap ended EXIT

if ! docker inspect "$SERVER" >/dev/null 2>&1; then
  say "images"
  if [ -z "$api" ]; then
    api=alshimy-rehearsal-api
    docker build --quiet ${REHEARSAL_BUILD_NETWORK:+--network "$REHEARSAL_BUILD_NETWORK"} --target runtime --tag "$api" "$REPO/backend"
  fi
  if [ -z "$web" ]; then
    web=alshimy-rehearsal-web
    docker build --quiet ${REHEARSAL_BUILD_NETWORK:+--network "$REHEARSAL_BUILD_NETWORK"} --tag "$web" "$REPO/frontend"
  fi
  docker build --quiet ${REHEARSAL_BUILD_NETWORK:+--network "$REHEARSAL_BUILD_NETWORK"} --tag alshimy-rehearsal-next --build-arg "API=$api" \
    --file "$HERE/next-schema.Dockerfile" "$REPO/backend"
  docker build --quiet ${REHEARSAL_BUILD_NETWORK:+--network "$REHEARSAL_BUILD_NETWORK"} --target proof --tag alshimy-rehearsal-youtube "$REPO/backend"
  docker build --quiet ${REHEARSAL_BUILD_NETWORK:+--network "$REHEARSAL_BUILD_NETWORK"} --tag alshimy-rehearsal-server \
    --file "$HERE/server.Dockerfile" "$HERE"

  say "an empty server"
  docker run --detach --name "$SERVER" --hostname server --privileged --cgroupns private \
    --tmpfs /run --tmpfs /run/lock --tmpfs /tmp:exec,mode=1777 \
    --volume "$SERVER-docker:/var/lib/docker" --volume "$SERVER-containerd:/var/lib/containerd" alshimy-rehearsal-server >/dev/null
  (cd "$REPO" && git ls-files --cached --others --exclude-standard -- backend/internal/db deploy) >"$WORK/files"
  docker exec "$SERVER" mkdir -p /root/source
  tar --create --directory "$REPO" --files-from "$WORK/files" | docker exec --interactive "$SERVER" tar --extract --no-same-owner --directory /root/source
  docker exec "$SERVER" /root/source/deploy/test/rehearsal-server.sh machine
  docker tag "$api" rehearsal/api
  docker tag "$web" rehearsal/web
  docker tag alshimy-rehearsal-next rehearsal/next
  docker tag alshimy-rehearsal-youtube rehearsal/youtube
  docker save rehearsal/api rehearsal/web rehearsal/next rehearsal/youtube | docker exec --interactive "$SERVER" docker load >/dev/null
  docker exec "$SERVER" /root/source/deploy/test/rehearsal-server.sh world
fi

# visitor ARGUMENTS…: Playwright on another machine, which knows the site by its name only.
visitor() {
  local address
  address="$(docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$SERVER")"
  docker exec "$SERVER" cat /srv/world/certs/world-ca.crt >"$WORK/world-ca.crt"
  docker exec "$SERVER" cat /root/passwords >"$WORK/passwords"
  chmod 755 "$WORK"
  # The files of the repository lie beside the work as they do in it: a helper of the browser tests reads what Caddy
  # says about the microphone, and the parts question and accounts read the list of routes.
  docker run --rm --ipc host --env-file "$WORK/passwords" --env-file "$HERE/askers.txt" --env-file "$HERE/learners.txt" --add-host "alshimy.com:$address" \
    --add-host "www.alshimy.com:$address" --add-host "media.alshimy.com:$address" --add-host "made-up-account.r2.cloudflarestorage.com:$address" \
    --add-host "api.telegram.org:$address" --add-host "mailbox.alshimy.test:$address" --volume "$REPO/deploy/caddy:/deploy/caddy:ro" --volume "$REPO/specs:/specs:ro" \
    --user "$(id -u):$(id -g)" --env HOME=/tmp --env NO_UPDATE_NOTIFIER=1 --env NODE_EXTRA_CA_CERTS=/trust/world-ca.crt --env ALSHIMY_E2E_EXTERNAL_ORIGIN=https://alshimy.com \
    --env ALSHIMY_PLAYWRIGHT_OUTPUT_DIR="/results/$part" --env ALSHIMY_PLAYWRIGHT_HTML_DIR=/tmp/report \
    --env REHEARSAL_FILM=/trust/film.mp4 --volume "$WORK:/trust:ro" --volume "$RESULTS:/results" --volume "$REPO/frontend:/work:ro" --workdir /work "$PLAYWRIGHT" npx playwright test "$@"
}

server() { docker exec "$SERVER" /root/source/deploy/test/rehearsal-server.sh "$1"; }

declare -A result
failed=0
for part in "${parts[@]}"; do
  say "$part"
  begun=$SECONDS
  code=0
  case "$part" in
    sign-in) visitor --project=rehearsal --grep "sign-in:" || code=$? ;;
    upload) { visitor --project=rehearsal --grep "upload:" && server upload; } || code=$? ;;
    film)
      # Playwright's image has no ffmpeg, so the one of the site draws the film: moving figures and a tone.
      { docker run --rm --entrypoint ffmpeg --user "$(id -u):$(id -g)" --volume "$WORK:/out" rehearsal/api -loglevel error \
        -f lavfi -i testsrc2=size=1280x720:rate=25 -f lavfi -i sine=frequency=440:sample_rate=48000 -t 20 \
        -c:v libx264 -preset ultrafast -pix_fmt yuv420p -c:a aac /out/film.mp4 \
        && visitor --project=rehearsal --grep "film:" && server film; } || code=$?
      ;;
    youtube) { visitor --project=rehearsal --grep "youtube:" && server youtube; } || code=$? ;;
    question)
      # Two people ask, and everything is looked through for them three times: while the site knows them, after the
      # 180 days, and after their questions were deleted.
      { server question-before && visitor --project=rehearsal --grep "question:" && server question \
        && visitor --project=rehearsal --grep "question-end:" && server question-after; } || code=$?
      ;;
    accounts)
      # A student learns, enters an exam and deletes the account. Everything is looked through for them before and after.
      { server accounts-before && visitor --project=rehearsal --grep "accounts:" && server accounts \
        && visitor --project=rehearsal --grep "accounts-end:" && server accounts-after; } || code=$?
      ;;
    crawl) visitor --project=site-check || code=$? ;;
    *) server "$part" || code=$? ;;
  esac
  if [ "$code" -eq 0 ]; then result[$part]="passed in $((SECONDS - begun)) s"; else result[$part]="FAILED" failed=1; fi
done

say "result"
for part in "${parts[@]}"; do printf '%-16s %s\n' "$part" "${result[$part]}"; done
exit "$failed"
