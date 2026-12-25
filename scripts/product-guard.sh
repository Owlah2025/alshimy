#!/usr/bin/env bash
#
# product-guard.sh — fail when the code still carries the platform this site was
# built from, or a capability this product does not have (FR-001, FR-004,
# SC-002; specs/001-foundation-shell/quickstart.md §4).
#
# WHAT IT CHECKS
#   1. The old product name appears nowhere outside docs/history/, the README's
#      note on where the code came from, and the documents that describe that
#      reuse on purpose: docs/product/ (the reuse map in ARCHITECTURE.md, the
#      design-system comparison), specs/, CLAUDE.md and .specify/ (the
#      constitution and its templates).
#   2. The words of removed capabilities (entitlements, bundles, instructors,
#      coupons, trusted devices) appear nowhere in the application: backend/,
#      frontend/, scripts/, .github/ and the compose and Docker files. They are
#      matched as whole words, so "bundler" in tsconfig is not a match.
#   3. Nothing in the application protects the playing of a video: no signed
#      address for reading, no playback session, no watermark (BR-C6, FR-025 of
#      spec 005). Everything on the site is free and open; an upload is still
#      sent to a signed address. Two tests hold these words to refuse them: the
#      player's, and the list of what no answer of the server may contain.
#   4. Nothing fetches a video from YouTube (BR-C8, FR-024 of spec 005): neither
#      the known programs and libraries for it, nor the address of its files. The
#      lists of packages are read too, because that is where one would come in.
#      One test holds the address to answer it itself.
#
# USAGE
#   scripts/product-guard.sh [repo-root]

set -euo pipefail

ROOT="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
cd "$ROOT"

if ! command -v rg >/dev/null 2>&1; then
  echo "product-guard: ripgrep (rg) is required" >&2
  exit 2
fi

fail=0

# The name is split so this file does not match itself.
old_name="grad""ex"

# --- 1. the old product name -------------------------------------------------
if name_hits=$(rg --hidden -n -i "$old_name" \
    --glob '!.git/**' \
    --glob '!docs/**' \
    --glob '!specs/**' \
    --glob '!README.md' \
    --glob '!CLAUDE.md' \
    --glob '!.specify/**' \
    --glob '!**/node_modules/**' \
    --glob '!**/package-lock.json' \
    .); then
  echo "product-guard: the old product name is still in the code:" >&2
  echo "$name_hits" >&2
  fail=1
fi

# --- 2. removed capabilities ---------------------------------------------------
removed=(
  -e 'entitlements?'
  -e 'bundles?'
  -e 'instructors?'
  -e 'coupons?'
  -e 'trusted_devices?'
)
if word_hits=$(rg --hidden -n -i -w "${removed[@]}" \
    --glob '!**/node_modules/**' \
    --glob '!**/package-lock.json' \
    --glob '!scripts/product-guard.sh' \
    backend frontend scripts .github); then
  echo "product-guard: a removed capability is still named in the application:" >&2
  echo "$word_hits" >&2
  fail=1
fi

# --- 3. protected playback ------------------------------------------------------
protected=(
  -e 'presign[a-z]*get'
  -e 'signed[ _-]?(playback|playlist|segment|manifest)'
  -e 'playback[ _-]?(token|session|lease|grant|cookie)'
  -e 'watermark'
  -e 'delivery_?store'
  -e 'device[ _-]?limit'
)
if protected_hits=$(rg --hidden -n -i "${protected[@]}" \
    --glob '!**/node_modules/**' \
    --glob '!**/package-lock.json' \
    --glob '!scripts/product-guard.sh' \
    --glob '!frontend/src/components/media/hls-engine.test.ts' \
    --glob '!backend/internal/httpapi/test_support_test.go' \
    backend frontend scripts .github); then
  echo "product-guard: something protects the playing of a video; everything here is open:" >&2
  echo "$protected_hits" >&2
  fail=1
fi

# --- 4. videos from YouTube -------------------------------------------------------
fetchers=(
  -e 'yt[-_]?dlp?'
  -e 'youtube[-_]?dlp?'
  -e 'youtubei\.js'
  -e 'pytube'
  -e 'you-get'
  -e 'kkdai/youtube'
  -e 'streamlink'
  -e 'googlevideo'
)
if fetch_hits=$(rg --hidden -n -i "${fetchers[@]}" \
    --glob '!**/node_modules/**' \
    --glob '!scripts/product-guard.sh' \
    --glob '!frontend/e2e/public/listen.spec.ts' \
    backend frontend scripts deploy .github); then
  echo "product-guard: something fetches a video from YouTube; an admin uploads the original file:" >&2
  echo "$fetch_hits" >&2
  fail=1
fi

if [ "$fail" -eq 0 ]; then
  echo "product-guard: ok"
fi
exit "$fail"
