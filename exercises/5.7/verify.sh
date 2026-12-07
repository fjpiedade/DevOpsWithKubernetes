#!/usr/bin/env bash
set -euo pipefail

kube=(kubectl --context k3d-k3s-default -n exercises)
url=$("${kube[@]}" get ksvc pingpong -o jsonpath='{.status.url}')
host=${url#http://}
host=${host#https://}
revision=$("${kube[@]}" get ksvc pingpong -o jsonpath='{.status.latestReadyRevisionName}')
selector="serving.knative.dev/revision=$revision"
port=${LOG_OUTPUT_LOCAL_PORT:-18057}
forward_log=$(mktemp)

"${kube[@]}" port-forward svc/log-output-svc "$port:80" > "$forward_log" 2>&1 &
forwarder=$!
trap 'kill "$forwarder" 2>/dev/null || true; rm -f "$forward_log"' EXIT

for ((attempt=0; attempt<30; attempt++)); do
  if grep -Fq "Forwarding from 127.0.0.1:$port" "$forward_log"; then break; fi
  if ! kill -0 "$forwarder" 2>/dev/null; then cat "$forward_log" >&2; exit 1; fi
  sleep 1
done
grep -Fq "Forwarding from 127.0.0.1:$port" "$forward_log"

pong() {
  curl -fsS --max-time 30 -H "Host: $host" http://127.0.0.1:8081/
}

check_log_output() {
  local expected=$1 output
  output=$(curl -fsS --max-time 20 "http://127.0.0.1:$port/")
  printf '%s\n' "$output"
  printf '%s\n' "$output" | grep -Fxq "Ping / Pongs: $expected"
}

"${kube[@]}" get ksvc,revision,pvc
first=$(pong)
printf 'Before idle: %s\n' "$first"
[[ $first =~ ^pong\ ([0-9]+)$ ]]
count=${BASH_REMATCH[1]}
check_log_output "$count"

for ((attempt=0; attempt<90; attempt++)); do
  pods=$("${kube[@]}" get pods -l "$selector" -o name)
  if [[ -z "$pods" ]]; then break; fi
  sleep 2
done
test -z "$pods"
printf 'Revision %s after idle: 0 pods\n' "$revision"

second=$(pong)
printf 'After idle: %s\n' "$second"
test "$second" = "pong $((count + 1))"
check_log_output "$((count + 1))"
"${kube[@]}" get pods -l "$selector"
