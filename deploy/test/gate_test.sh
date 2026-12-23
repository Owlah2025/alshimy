#!/usr/bin/env bash
#
# gate_test.sh KEY KNOWN STRANGER — on the server of a rehearsal: what somebody
# with the deploy key cannot do (T040). KEY is its private half, KNOWN a commit
# of main, STRANGER one that is not part of main. Nothing may change.

set -euo pipefail

KEY="$1" KNOWN="$2" STRANGER="$3"
ROOT=/srv/alshimy
fail() { echo "gate_test: $1" >&2; exit 1; }
# github WORDS [SSH-OPTIONS…]
github() { ssh -q -o BatchMode=yes -o StrictHostKeyChecking=no -i "$KEY" "${@:2}" -- deploy@127.0.0.1 "$1"; }
picture() { { docker ps --quiet | sort; ls -la "$ROOT" "$ROOT/releases" "$ROOT/state"; cat "$ROOT/releases/history.jsonl"; } | md5sum; }

before="$(picture)"
rm -f /tmp/reached
asked=0
while IFS= read -r words; do
  asked=$((asked + 1))
  code=0
  github "$words" >/tmp/gate.said 2>&1 </dev/null || code=$?
  [ "$code" -eq 2 ] || { cat /tmp/gate.said >&2; fail "\"$words\" ends with $code instead of 2"; }
done <<LIST

release
release main
release HEAD
release ${KNOWN:0:7}
release $KNOWN x
release  $KNOWN
 release $KNOWN
release $KNOWN; touch /tmp/reached
release $KNOWN && touch /tmp/reached
release \$(touch /tmp/reached)
release \`touch /tmp/reached\`
release ${KNOWN^^}
release ${KNOWN}0
release 0000000000000000000000000000000000000000
release $STRANGER
release ../../../tmp/$KNOWN
rollback now
rollback --restore-backup daily/2026-12-23T010000Z
status; id
restart
--install $KNOWN
bash
$ROOT/releases/current/scripts/release.sh $KNOWN
LIST
[ "$asked" -ge 20 ] || fail "only $asked requests were tried"
[ ! -e /tmp/reached ] || fail "a word of a request was run"
# More than one line is one request too.
code=0
github "status
release $KNOWN" >/dev/null 2>&1 </dev/null || code=$?
[ "$code" -eq 2 ] || fail "two lines end with $code instead of 2"

# No terminal, no tunnel, no file.
github status -N -L 127.0.0.1:5999:127.0.0.1:22 >/dev/null 2>&1 </dev/null &
tunnel=$!
sleep 2
# At the other end of an open tunnel SSH would say its name.
heard="$(timeout 5 bash -c 'exec 3<>/dev/tcp/127.0.0.1/5999 && head -c 4 <&3' 2>/dev/null || true)"
kill "$tunnel" 2>/dev/null || true
[ "$heard" != SSH- ] || fail "the deploy key opens a tunnel"
if sftp -q -o BatchMode=yes -o StrictHostKeyChecking=no -i "$KEY" deploy@127.0.0.1 </dev/null >/dev/null 2>&1; then fail "the deploy key moves files"; fi

# And if somebody became the user "deploy" in another way.
as_deploy() { su deploy --shell /bin/bash --command "$1" >/dev/null 2>&1; }
as_deploy true || fail "the test cannot become deploy"
if as_deploy "touch $ROOT/x || touch $ROOT/state/x || touch $ROOT/releases/x || touch $ROOT/repo/x"; then fail "deploy can write in $ROOT"; fi
for file in env/app.env env/generated.env env/providers.env env/backup.key tls/origin.key; do
  if as_deploy "cat $ROOT/$file"; then fail "deploy can read $file"; fi
done
if as_deploy "docker ps"; then fail "deploy can use Docker"; fi
if as_deploy "sudo -n id" || as_deploy "sudo -n /usr/bin/bash -c id" || as_deploy "sudo -n $ROOT/releases/current/scripts/release.sh --status"; then fail "deploy can use sudo for something else"; fi
[ "$(id -nG deploy)" = deploy ] || fail "deploy is in another group: $(id -nG deploy)"

[ "$(picture)" = "$before" ] || fail "something changed"
echo "gate_test: ok, $asked requests refused"
