#!/usr/bin/env bash
#
# first-admin.sh — makes the first admin of the site, on the server's console
# (specs/009-deployment/contracts/operations.md). It asks for everything. The
# password is typed unseen and goes through the surroundings of one container
# that is gone afterwards: into no argument, no process list and no history.
# The site asks for a new one at the first sign-in.

set -euo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"

[ $# -eq 0 ] || stop 2 "takes no arguments; it asks"
commit="$(current)"
[ -n "$commit" ] || stop 2 "nothing is released yet"

read -rp "Email: " email
read -rp "Name: " name
read -rsp "Password: " BOOTSTRAP_ADMIN_PASSWORD
echo
read -rsp "The same again: " again
echo
[ "$BOOTSTRAP_ADMIN_PASSWORD" = "$again" ] || stop 2 "the two passwords differ"
unset again

confirm=()
if [ "$(env_value "$ROOT/env/app.env" APP_ENV)" = production ]; then confirm=(-confirm-production); fi
export BOOTSTRAP_ADMIN_PASSWORD
stack "$commit" run --rm --no-deps -T -e BOOTSTRAP_ADMIN_PASSWORD api alshimy-bootstrap-admin \
  -email "$email" -display-name "$name" -operation-id first-admin -principal server-console "${confirm[@]}" </dev/null
unset BOOTSTRAP_ADMIN_PASSWORD
