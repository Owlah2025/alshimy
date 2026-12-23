#!/usr/bin/env bash
#
# keep-logs.sh — a container's log goes with the container. For the last part of
# the rehearsal (no secret in any log) this keeps all of them.

set -euo pipefail

docker events --filter event=start --format '{{.Actor.ID}}' | while read -r id; do
  docker logs --follow "$id" >>/srv/world/log/containers.log 2>&1 &
done
