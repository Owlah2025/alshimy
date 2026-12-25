#!/bin/sh
#
# look-for-keys.sh — runs inside the worker's container, as the worker's user and
# with an empty environment: as a film would that broke out of ffmpeg. While the
# container's check comes and goes three times, it tries to read what every
# process was started with.
#
# It ends with 1 when it can read a key, and with 2 when it saw no worker or
# fewer than three checks, because then it has shown nothing.

worker=no
checks=' '
count=0
end=$(($(date +%s) + 90))
while [ "$count" -lt 3 ] && [ "$(date +%s)" -lt "$end" ]; do
  for process in /proc/[0-9]*; do
    command="$(tr '\0' ' ' <"$process/cmdline")" || continue
    if grep -qE 'made-up|S3_SECRET_KEY|DATABASE_URL|REDIS_PASSWORD' "$process/environ"; then
      echo "look-for-keys: the keys of \"$command\" can be read"
      exit 1
    fi
    case "$command" in
      'alshimy-worker -check-reachable '*)
        case "$checks" in
          *" $process "*) ;;
          *) checks="$checks$process " count=$((count + 1)) ;;
        esac
        ;;
      'alshimy-worker '*) worker=yes ;;
    esac
  done
done 2>/dev/null
echo "look-for-keys: worker seen: $worker, checks seen: $count, no key could be read"
[ "$worker" = yes ] && [ "$count" -ge 3 ] || exit 2
