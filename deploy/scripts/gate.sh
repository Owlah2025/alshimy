#!/usr/bin/env bash
#
# gate.sh — installed by server-setup.sh as /usr/local/sbin/alshimy-gate: the only
# program that the deploy key can start (specs/009-deployment/contracts/operations.md).
#
# It knows three words, which SSH hands over in SSH_ORIGINAL_COMMAND:
#   release <40 hex characters>, rollback, status
# Everything else ends with 2, and so does a commit that is not part of main or
# has no images. Nothing of the commit runs before that is sure.
#
# It stands alone, because a release does not replace it.

set -euo pipefail
export LC_ALL=C PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
umask 077

ROOT=/srv/alshimy
IMAGES=ghcr.io/owlah2025
words="${SSH_ORIGINAL_COMMAND:-}"

refuse() {
  echo "gate: $1" >&2
  exit 2
}

# follow PROGRAM ARGUMENTS…: starts it in a session of its own and shows its log.
# When the connection is cut, this program ends and the other one does not.
follow() {
  local log="$ROOT/state/log" name process code
  mkdir -p "$log"
  find "$log" -type f -mtime +60 -delete
  name="$log/$(date -u +%Y-%m-%dT%H%M%SZ)-$$"
  : >"$name.log"
  # shellcheck disable=SC2016 # The inner shell reads them.
  setsid bash -c 'name="$1"; shift; code=0; "$@" >"$name.log" 2>&1 </dev/null || code=$?; echo "$code" >"$name.exit"' \
    gate "$name" "$@" </dev/null >/dev/null 2>&1 &
  process=$!
  tail --quiet --lines=+1 --follow --sleep-interval=0.5 --pid="$process" "$name.log" || true
  wait "$process" || true
  code="$(cat "$name.exit" 2>/dev/null || echo 3)"
  exit "$code"
}

if [[ "$words" =~ ^release\ ([0-9a-f]{40})$ ]]; then
  commit="${BASH_REMATCH[1]}"
  cd "$ROOT/repo"
  git fetch --quiet origin +refs/heads/main:refs/remotes/origin/main || refuse "GitHub does not answer"
  git merge-base --is-ancestor "$commit" refs/remotes/origin/main 2>/dev/null || refuse "this commit is not part of main"
  for image in alshimy-api alshimy-web; do
    docker manifest inspect "$IMAGES/$image:$commit" >/dev/null 2>&1 || refuse "there is no image $image of this commit"
  done
  folder="$ROOT/releases/$commit"
  if [ ! -d "$folder" ]; then
    umask 022
    rm -rf "$folder.new"
    mkdir "$folder.new"
    git archive "$commit:deploy" | tar -x -C "$folder.new"
    mv "$folder.new" "$folder"
    umask 077
  fi
  follow "$folder/scripts/release.sh" "$commit"
fi

current="$ROOT/releases/current/scripts/release.sh"
case "$words" in
  rollback)
    [ -x "$current" ] || refuse "nothing is released yet"
    follow "$current" --rollback
    ;;
  status)
    [ -x "$current" ] || refuse "nothing is released yet"
    exec "$current" --status
    ;;
  *) refuse "only: release <commit>, rollback, status" ;;
esac
