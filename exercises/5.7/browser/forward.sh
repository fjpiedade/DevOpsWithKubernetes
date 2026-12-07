#!/usr/bin/env bash
set -euo pipefail

kube=(kubectl --context k3d-k3s-default -n envoy-gateway-system)
selector='gateway.envoyproxy.io/owning-gateway-namespace=exercises,gateway.envoyproxy.io/owning-gateway-name=log-output'
service=$("${kube[@]}" get svc -l "$selector" -o jsonpath='{.items[0].metadata.name}')
exec "${kube[@]}" port-forward "svc/$service" "${1:-18057}:80"
