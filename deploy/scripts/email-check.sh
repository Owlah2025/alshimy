#!/usr/bin/env bash
#
# email-check.sh — asks Resend whether the site's domain may send, on the
# server's console (specs/009-deployment/contracts/operations.md). The key of the
# site may only send and cannot answer that, so this asks for a second one with
# full access, which is made for these five minutes. It is typed unseen and kept
# nowhere.

set -euo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"

[ $# -eq 0 ] || stop 2 "takes no arguments; it asks"
commit="$(current)"
[ -n "$commit" ] || stop 2 "nothing is released yet"

read -rsp "The temporary key with full access: " EMAIL_API_KEY
echo
[ -n "$EMAIL_API_KEY" ] || stop 2 "no key"
export EMAIL_API_KEY
code=0
stack "$commit" run --rm --no-deps -T -e EMAIL_API_KEY worker alshimy-email-preflight </dev/null || code=1
unset EMAIL_API_KEY
step "delete that key at Resend now"
exit "$code"
