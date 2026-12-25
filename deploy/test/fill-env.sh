#!/usr/bin/env bash
#
# fill-env.sh FOLDER — makes the env files of a server in FOLDER for a test: the
# examples of deploy/env with made-up values in the right form. None opens
# anything. Values that are there already stay (make-secrets.sh does the same).

set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
FOLDER="$1"

# fill FILE NAME=VALUE…: copies the example and gives the names their values.
fill() {
  local file="$1" pair
  shift
  cp "$HERE/../env/$file.example" "$FOLDER/env/$file"
  chmod 600 "$FOLDER/env/$file"
  for pair in "$@"; do
    grep -q "^${pair%%=*}=" "$FOLDER/env/$file" || { echo "fill-env: $file.example has no ${pair%%=*}" >&2; exit 1; }
    sed -i "s|^${pair%%=*}=.*|${pair%%=*}='${pair#*=}'|" "$FOLDER/env/$file"
  done
}

mkdir -p "$FOLDER/env"
fill app.env \
  S3_ENDPOINT=https://made-up-account.r2.cloudflarestorage.com \
  S3_PRESIGN_ENDPOINT=https://made-up-account.r2.cloudflarestorage.com \
  COMPROMISED_PASSWORD_ADAPTER_APPROVED=true \
  HUMAN_CHECK_SITE_KEY=0x4AAAAAAAmade-up-site \
  CLOUDFLARE_ZONE_ID=00000000000000000000000000000000
# With a $ in it, as a real key may have: Compose must hand it on as it is.
fill providers.env \
  S3_ACCESS_KEY=made-up-access \
  "S3_SECRET_KEY=made-up\$secret" \
  EMAIL_API_KEY=re_made-up-key \
  HUMAN_CHECK_SECRET_KEY=0x4AAAAAAAmade-up-secret \
  CLOUDFLARE_PURGE_TOKEN=made-up-token \
  YOUTUBE_API_KEY=made-up-youtube-key \
  TELEGRAM_BOT_TOKEN=100000000:made-up-telegram-token-of-no-bot
fill backup.env \
  BACKUP_S3_ENDPOINT=https://made-up-account.r2.cloudflarestorage.com \
  BACKUP_BUCKET=alshimy-backups \
  BACKUP_ACCESS_KEY=made-up-backup \
  BACKUP_SECRET_KEY=made-up-backup-secret \
  BACKUP_AGE_RECIPIENT=age1made-up \
  PING_BACKUP_URL=http://127.0.0.1:9/backup \
  PING_RESTORE_URL=http://127.0.0.1:9/restore \
  PING_HOST_URL=http://127.0.0.1:9/host
