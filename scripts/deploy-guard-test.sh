#!/usr/bin/env bash
#
# Shows that deploy-guard.sh finds each thing it looks for: a small repository
# that is fine, and one fault at a time. It is made in a temporary folder,
# because a public repository should not hold even a made-up private key.

set -euo pipefail

GUARD="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/deploy-guard.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
DIGEST="sha256:$(printf '0%.0s' {1..64})"

fresh() {
  rm -rf "$WORK/repo"
  mkdir -p "$WORK/repo/deploy/env" "$WORK/repo/deploy/scripts" "$WORK/repo/.github/workflows"
  cd "$WORK/repo"
  printf 'APP_ENV=production\nCOMPROMISED_PASSWORD_ADAPTER_APPROVED=false\n' >deploy/env/app.env.example
  printf '# from Resend\nEMAIL_API_KEY=\nS3_SECRET_KEY=\n' >deploy/env/providers.env.example
  printf 'on:\n  workflow_run:\n    workflows: [CI]\n  workflow_dispatch:\njobs:\n  images:\n    steps:\n      - run: docker push x\n        push: true\n' >.github/workflows/deploy.yml
  # shellcheck disable=SC2016 # Compose reads the name, not this shell.
  printf 'services:\n  api:\n    image: ghcr.io/owlah2025/alshimy-api:${COMMIT}\n  redis:\n    image: redis:7@%s\n' "$DIGEST" >deploy/compose.yaml
  printf '#!/usr/bin/env bash\nset -euo pipefail\necho "ok"\n' >deploy/scripts/good.sh
}

expect() {
  local name="$1" want="$2" output
  if output="$("$GUARD" "$WORK/repo" 2>&1)"; then
    echo "deploy-guard-test: '$name' was not found" >&2
    exit 1
  fi
  if ! grep -qF -- "$want" <<<"$output"; then
    printf "deploy-guard-test: '%s' ended with another message:\n%s\n" "$name" "$output" >&2
    exit 1
  fi
  if grep -qF 'made-up-value' <<<"$output"; then
    echo "deploy-guard-test: '$name' repeats the value it found" >&2
    exit 1
  fi
}

fresh
"$GUARD" "$WORK/repo" >/dev/null || { echo "deploy-guard-test: a clean repository is refused" >&2; exit 1; }

for file in backend/.env deploy/env/providers.env .env.production; do
  fresh; mkdir -p "$(dirname "$file")"; echo 'KEY=made-up-value' >"$file"
  expect "$file" "an env file is committed"
done

fresh; printf -- '-----BEGIN %s-----\nmade-up-value\n' 'EC PRIVATE KEY' >notes.md
expect "a private key" "a private key is committed"
fresh; printf 'AGE-SECRET-KEY-%s\n' '1MADEUP' >deploy/backup.txt
expect "a key of age" "a private key is committed"

for line in 'EMAIL_API_KEY=made-up-value' '# EMAIL_API_KEY=made-up-value' "BACKUP_BUCKET='made-up-value'"; do
  fresh; echo "$line" >>deploy/env/app.env.example
  expect "$line" "an example gives a value to a secret name"
done

fresh; sed -i 's/^on:/on:\n  push:\n    branches: [main]/' .github/workflows/deploy.yml
expect "a push trigger" "deploy.yml starts on a push"
fresh; printf 'on: [workflow_dispatch, push]\njobs: {}\n' >.github/workflows/deploy.yml
expect "a push trigger in a list" "deploy.yml starts on a push"

fresh; printf '  caddy:\n    image: caddy:2.10\n' >>deploy/compose.yaml
expect "an image by name" "an image without a digest"

fresh
# shellcheck disable=SC2016 # The fault is the unquoted variable in the file.
printf '#!/usr/bin/env bash\nrm -r $1/files\n' >deploy/scripts/bad.sh
expect "a careless script" "shellcheck refuses a script"

echo "deploy-guard-test: ok"
