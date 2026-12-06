#!/usr/bin/env bash
set -euo pipefail

exercise_dir=$(cd "$(dirname "$0")" && pwd)
cluster=${1:-k3s-default}
build_dir=$(mktemp -d)
trap 'rm -rf "$build_dir"' EXIT
node_arch=$(kubectl --context "k3d-$cluster" get nodes -o jsonpath='{.items[0].status.nodeInfo.architecture}')

cat > "$build_dir/Dockerfile" <<'DOCKERFILE'
FROM scratch
COPY app /app
ENTRYPOINT ["/app"]
DOCKERFILE

images=()
if [[ $# -le 1 ]]; then
  components=(log-writer log-reader greeter ping-pong)
else
  components=("${@:2}")
fi
for component in "${components[@]}"; do
  source="$exercise_dir/$component/main.go"
  if [[ $component == log-writer ]]; then
    source="$exercise_dir/../4.7/log-output/log-writer/main.go"
  elif [[ $component == ping-pong ]]; then
    source="$exercise_dir/../2.5/ping-pong/main.go"
  fi
  CGO_ENABLED=0 GOOS=linux GOARCH="$node_arch" go build -o "$build_dir/app" "$source"
  image="log-app-5-3/$component:1"
  docker build --platform "linux/$node_arch" --tag "$image" "$build_dir"
  images+=("$image")
done

k3d image import --cluster "$cluster" "${images[@]}"
