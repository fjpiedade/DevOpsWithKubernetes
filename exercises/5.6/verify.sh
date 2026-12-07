#!/usr/bin/env bash
set -euo pipefail

exercise_dir=$(cd "$(dirname "$0")" && pwd)
kube=(kubectl --context k3d-k3s-default -n default)
url=$("${kube[@]}" get ksvc hello -o jsonpath='{.status.url}')
host=${url#http://}
host=${host#https://}
endpoint=${1:-http://127.0.0.1:8081/}
request() {
  curl -fsS --max-time 25 -H "Host: $host" "$endpoint"
}

"${kube[@]}" get ksvc,revision
response=$(request)
printf 'First response: %s\n' "$response"
test "$response" = 'Hello World!'

deployment=hello-v1-deployment
"${kube[@]}" wait --for='jsonpath={.spec.replicas}=0' \
  "deployment/$deployment" --timeout=180s
selector=serving.knative.dev/revision=hello-v1
if [[ -n $("${kube[@]}" get pods -l "$selector" -o name) ]]; then
  "${kube[@]}" wait --for=delete pod -l "$selector" --timeout=90s
fi
test -z "$("${kube[@]}" get pods -l "$selector" -o name)"
"${kube[@]}" get deployment "$deployment"
printf 'Pods before the request: 0\n'
response=$(request)
printf 'Response after scale-to-zero: %s\n' "$response"
test "$response" = 'Hello World!'

HOST_HEADER="$host" ENDPOINT="$endpoint" python3 - <<'PY' &
import concurrent.futures
import os
import time
import urllib.request

deadline = time.monotonic() + 40

def send_requests():
    count = 0
    while time.monotonic() < deadline:
        request = urllib.request.Request(
            os.environ["ENDPOINT"], headers={"Host": os.environ["HOST_HEADER"]}
        )
        with urllib.request.urlopen(request, timeout=25) as response:
            if response.read().strip() != b"Hello World!":
                raise RuntimeError("Unexpected response from hello-v1")
        count += 1
    return count

with concurrent.futures.ThreadPoolExecutor(max_workers=24) as pool:
    print("Successful load requests:", sum(pool.map(lambda _: send_requests(), range(24))))
PY
load=$!
trap 'kill "$load" 2>/dev/null || true' EXIT
peak=0
for ((i=0; i<20; i++)); do
  replicas=$("${kube[@]}" get deployment "$deployment" -o jsonpath='{.status.readyReplicas}')
  replicas=${replicas:-0}
  printf '%s ready replicas: %s\n' "$(date -u +%FT%TZ)" "$replicas"
  if ((replicas > peak)); then peak=$replicas; fi
  sleep 2
done
wait "$load"
trap - EXIT
test "$peak" -gt 1

"${kube[@]}" apply -f "$exercise_dir/hello-split.yaml"
"${kube[@]}" wait --for=condition=Ready revision/hello-v2 --timeout=180s
"${kube[@]}" wait --for=condition=Ready ksvc/hello --timeout=180s
"${kube[@]}" get ksvc hello -o jsonpath='{range .status.traffic[*]}{.revisionName}{" "}{.percent}{"%\n"}{end}'
results=$(for ((i=0; i<100; i++)); do request || exit 1; done | sort | uniq -c)
printf '%s\n' "$results"
printf '%s\n' "$results" | grep -q 'Hello World!'
printf '%s\n' "$results" | grep -q 'Hello Knative!'
