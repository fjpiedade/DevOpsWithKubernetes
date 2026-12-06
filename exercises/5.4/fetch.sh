#!/bin/sh
set -eu

url="$1"
temporary=$(mktemp /www/.index.XXXXXX)
trap 'rm -f "$temporary"' EXIT
source_url=$(curl --fail --silent --show-error --location \
  --retry 2 --connect-timeout 10 --max-time 60 \
  --proto '=https' --proto-redir '=https' \
  --user-agent 'DevOpsWithKubernetes-Exercise-5.4/1.0 (https://github.com/fjpiedade/DevOpsWithKubernetes)' \
  --output "$temporary" --write-out '%{url_effective}' "$url")

test -s "$temporary"
chmod 0644 "$temporary"
mv -f "$temporary" /www/index.html
printf '%s published %s\n' "$(date -u +%FT%TZ)" "$source_url"
