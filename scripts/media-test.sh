#!/usr/bin/env bash
#
# media-test.sh — run the tests of internal/media in the image that is shipped,
# with its own ffmpeg (005, FR-039). A test with another ffmpeg proves nothing
# about the one that reads people's files.
#
# It fails when a test fails, when a test was skipped, and when the image's ffmpeg
# is older than 8.1: from there on it holds the repairs research R15 asks for.
#
# USAGE
#   DATABASE_URL=… REDIS_URL=… scripts/media-test.sh [arguments of the test program]
#
#   MEDIA_TEST_NETWORK   the network the container joins, "host" when not given

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE="alshimy-media-test"
: "${DATABASE_URL:?}" "${REDIS_URL:?}"

docker build --quiet --target media-test --tag "$IMAGE" "$ROOT/backend" >/dev/null

version="$(docker run --rm --entrypoint ffmpeg "$IMAGE" -version | sed -n '1s/^ffmpeg version \([0-9]*\.[0-9]*\).*/\1/p')"
if [ "$(printf '%s\n' 8.1 "$version" | sort -V | head -n 1)" != 8.1 ]; then
  echo "media-test: the image has ffmpeg '$version', and 8.1 is the oldest allowed" >&2
  exit 1
fi
echo "media-test: ffmpeg $version"

output="$(mktemp)"
trap 'rm -f "$output"' EXIT
docker run --rm --network "${MEDIA_TEST_NETWORK:-host}" -e DATABASE_URL -e REDIS_URL "$IMAGE" \
  -test.v -test.timeout=30m "$@" | tee "$output"
if grep -E '^ *--- SKIP' "$output" >&2; then
  echo "media-test: a test was skipped, so nothing is known about it" >&2
  exit 1
fi
