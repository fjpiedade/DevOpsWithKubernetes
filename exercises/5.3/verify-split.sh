#!/usr/bin/env bash
set -euo pipefail

url=${1:-http://127.0.0.1:18054/}
requests=${2:-100}
for ((request=1; request<=requests; request++)); do
  if page=$(curl --fail --silent --show-error --max-time 10 "$url"); then
    case "$page" in
      *"Greeting: Hello from greeter v1") printf '%s\n' v1 ;;
      *"Greeting: Olá from greeter v2") printf '%s\n' v2 ;;
      *) printf '%s\n' unexpected-greeting ;;
    esac
  else
    printf '%s\n' request-failed
  fi
done | sort | uniq -c
