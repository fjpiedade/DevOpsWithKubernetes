#!/bin/sh
set -eu

while :; do
  sample=$(od -An -N4 -tu4 /dev/urandom)
  delay=$((300 + sample % 601))
  printf '%s waiting %s seconds\n' "$(date -u +%FT%TZ)" "$delay"
  sleep "$delay"
  if ! sh /scripts/fetch.sh https://en.wikipedia.org/wiki/Special:Random; then
    printf '%s refresh failed; retaining current page\n' "$(date -u +%FT%TZ)" >&2
  fi
done
