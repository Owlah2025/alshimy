#!/usr/bin/env bash
#
# deploy-guard.sh — what may not be in this public repository, and how deploy/
# has to look.
#
# WHAT IT CHECKS
#   1. No env file is committed; only examples are.
#   2. No private key is committed, in no file.
#   3. The examples in deploy/env/ give no value to a name that holds a secret
#      or says where the server and its backups are.
#   4. .github/workflows/deploy.yml does not start on a push. A push starts
#      ci.yml, and a release starts only after it (contracts/operations.md).
#   5. Every image of deploy/compose.yaml is pinned by its digest, except the
#      two that this repository builds.
#   6. shellcheck accepts every script of deploy/.
#
# USAGE
#   scripts/deploy-guard.sh [repo-root]     # defaults to the repository root
#
# scripts/deploy-guard-test.sh shows that each check finds what it looks for.

set -euo pipefail

ROOT="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
cd "$ROOT"

# The names of generated.env, providers.env and backup.env
# (specs/009-deployment/contracts/configuration.md).
SECRET_NAMES='POSTGRES_PASSWORD|DATABASE_URL|REDIS_PASSWORD|SESSION_CSRF_KEY|ANONYMOUS_COOKIE_SIGNING_KEY|ANONYMOUS_CSRF_KEY|IDENTITY_OTP_PEPPER|ADMISSION_LIMITER_HMAC_KEY|OUTBOX_PROTECTED_PAYLOAD_KEY|S3_ACCESS_KEY|S3_SECRET_KEY|EMAIL_API_KEY|HUMAN_CHECK_SECRET_KEY|CLOUDFLARE_PURGE_TOKEN|YOUTUBE_API_KEY|QUESTION_KEY|TELEGRAM_BOT_TOKEN|TELEGRAM_WEBHOOK_SECRET|BACKUP_[A-Z0-9_]+|PING_[A-Z0-9_]+'
OWN_IMAGE='ghcr\.io/owlah2025/alshimy-(api|web):'

failed=0
fail() {
  echo "deploy-guard: $1" >&2
  printf '  %s\n' "${2//$'\n'/$'\n'  }" >&2
  failed=1
}

# In a checkout: what is or would be committed. Elsewhere (the test): all files.
if [ -e .git ]; then
  FILES="$(git ls-files --cached --others --exclude-standard)"
else
  FILES="$(find . -type f | sed 's|^\./||')"
fi

found="$(grep -E '(^|/)([^/]*\.env|\.env(\.[^/]*)?)$' <<<"$FILES" | grep -vE '\.example$' || true)"
[ -z "$found" ] || fail "an env file is committed; only *.example may be" "$found"

found="$(while IFS= read -r file; do
  if [ -f "$file" ] && grep -qIE -e '-----BEGIN ([A-Z0-9]+ )*PRIVATE KEY-----' -e 'AGE-SECRET-KEY-1[A-Z0-9]' -- "$file"; then echo "$file"; fi
done <<<"$FILES")"
[ -z "$found" ] || fail "a private key is committed" "$found"

if [ -d deploy/env ]; then
  # Names only: a value that got here by mistake must not stand in the log too.
  found="$(grep -nHE "^[[:space:]]*#?[[:space:]]*(export[[:space:]]+)?($SECRET_NAMES)[[:space:]]*=[[:space:]]*[^[:space:]]" deploy/env/*.env.example | sed 's/=.*//' || true)"
  [ -z "$found" ] || fail "an example gives a value to a secret name" "$found"
fi

if [ -f .github/workflows/deploy.yml ]; then
  found="$(awk '
    /^["'\'']?on["'\'']?:/ { inside = 1; if ($0 ~ /[^a-z_]push([^a-z_]|$)/) print FNR ": " $0; next }
    /^[^[:space:]#]/ { inside = 0 }
    inside && /^[[:space:]]+(-[[:space:]]*)?["'\'']?push["'\'']?[[:space:]]*(:|$)/ { print FNR ": " $0 }
  ' .github/workflows/deploy.yml)"
  [ -z "$found" ] || fail "deploy.yml starts on a push" "$found"
fi

if [ -f deploy/compose.yaml ]; then
  found="$(grep -nE '^[[:space:]]*image:' deploy/compose.yaml | grep -vE "@sha256:[0-9a-f]{64}[\"']?([[:space:]]|\$)|image:[[:space:]]*[\"']?$OWN_IMAGE" || true)"
  [ -z "$found" ] || fail "an image without a digest" "$found"
fi

scripts="$(grep -E '^(deploy/.*|scripts/deploy-guard(-test)?)\.sh$' <<<"$FILES" || true)"
if [ -n "$scripts" ]; then
  if ! command -v shellcheck >/dev/null; then
    fail "shellcheck is not installed, so the scripts are not checked" "$scripts"
  else
    found="$(tr '\n' '\0' <<<"$scripts" | xargs -0 -r shellcheck --external-sources --source-path=SCRIPTDIR --format=gcc || true)"
    [ -z "$found" ] || fail "shellcheck refuses a script" "$found"
  fi
fi

[ "$failed" -eq 0 ] || exit 1
echo "deploy-guard: ok"
