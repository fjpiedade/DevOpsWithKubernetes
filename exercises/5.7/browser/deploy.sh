#!/usr/bin/env bash
set -euo pipefail

browser_dir=$(cd "$(dirname "$0")" && pwd)
kube=(kubectl --context k3d-k3s-default)
"${kube[@]}" apply --server-side -f https://github.com/envoyproxy/gateway/releases/download/v1.10.0/install.yaml
"${kube[@]}" -n envoy-gateway-system wait --for=condition=Available deployment/envoy-gateway --timeout=300s
"${kube[@]}" apply -f "$browser_dir/gateway.yaml"
"${kube[@]}" -n exercises wait --for=condition=Programmed gateway/log-output --timeout=180s
"${kube[@]}" -n exercises get httproute log-output -o yaml
