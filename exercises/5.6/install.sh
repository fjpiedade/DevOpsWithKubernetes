#!/usr/bin/env bash
set -euo pipefail

exercise_dir=$(cd "$(dirname "$0")" && pwd)
context=k3d-k3s-default
serving=https://github.com/knative/serving/releases/download/knative-v1.24.1
kourier=https://github.com/knative-extensions/net-kourier/releases/download/knative-v1.24.2
kube=(kubectl --context "$context")

"${kube[@]}" --request-timeout=15s get --raw=/readyz
"${kube[@]}" wait --for=condition=Ready node --all --timeout=90s
"${kube[@]}" apply -f "$serving/serving-crds.yaml"
"${kube[@]}" wait --for=condition=Established --timeout=90s crd/services.serving.knative.dev
"${kube[@]}" apply -f "$serving/serving-core.yaml"
"${kube[@]}" apply -f "$kourier/kourier.yaml"
"${kube[@]}" -n knative-serving patch configmap config-network --type merge \
  --patch-file "$exercise_dir/config-network.patch.yaml"
"${kube[@]}" -n knative-serving wait --for=condition=Available deployment --all --timeout=300s
"${kube[@]}" -n kourier-system wait --for=condition=Available deployment --all --timeout=300s
"${kube[@]}" apply -f "$serving/serving-default-domain.yaml"
"${kube[@]}" -n knative-serving wait --for=condition=Complete job/default-domain --timeout=180s
