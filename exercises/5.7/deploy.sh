#!/usr/bin/env bash
set -euo pipefail

exercise_dir=$(cd "$(dirname "$0")" && pwd)
cluster=k3s-default
kube=(kubectl --context "k3d-$cluster")

"${kube[@]}" -n knative-serving wait --for=condition=Available deployment --all --timeout=90s
"${kube[@]}" -n kourier-system wait --for=condition=Available deployment --all --timeout=90s
node_arch=$("${kube[@]}" get nodes -o jsonpath='{.items[0].status.nodeInfo.architecture}')
docker build --platform "linux/$node_arch" -t log-output-5-7/reader:1 "$exercise_dir/log-reader"
k3d image import --cluster "$cluster" log-output-5-7/reader:1

"${kube[@]}" apply -f "$exercise_dir/namespace.yaml"
secret=$("${kube[@]}" -n exercises get secret postgres-secret --ignore-not-found -o name)
if [[ -z "$secret" ]]; then
  password=$(openssl rand -hex 24)
  printf '%s' "$password" | "${kube[@]}" -n exercises create secret generic postgres-secret \
    --from-literal=POSTGRES_USER=pingpong \
    --from-literal=POSTGRES_DB=pingpong \
    --from-file=POSTGRES_PASSWORD=/dev/stdin
fi
"${kube[@]}" apply -k "$exercise_dir"
"${kube[@]}" -n exercises rollout status statefulset/postgres --timeout=180s
"${kube[@]}" -n exercises rollout status deployment/log-output --timeout=180s
"${kube[@]}" -n exercises wait --for=condition=Ready ksvc/pingpong --timeout=180s
