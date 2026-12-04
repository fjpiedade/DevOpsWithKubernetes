#!/usr/bin/env bash
set -euo pipefail

case "$DEPLOY_ENV" in
  staging|production) ;;
  *) echo "Unexpected deployment environment: $DEPLOY_ENV" >&2; exit 1 ;;
esac

test "$(git rev-parse HEAD)" = "$SOURCE_SHA"
branch="todo-4-9-$DEPLOY_ENV"
ref="refs/heads/$branch"
overlay="exercises/4.9/overlays/$DEPLOY_ENV"

(
  cd "$overlay"
  kustomize edit set image \
    "fjpiedade/broadcaster=fjpiedade/broadcaster:$SOURCE_SHA" \
    "fjpiedade/todo-app=fjpiedade/todo-app:$SOURCE_SHA" \
    "fjpiedade/todo-backend=fjpiedade/todo-backend:$SOURCE_SHA" \
    "fjpiedade/todo-generator=fjpiedade/todo-generator:$SOURCE_SHA"
  kustomize build . >/dev/null
)
index_dir=$(mktemp -d)
trap 'rm -rf "$index_dir"' EXIT
export GIT_INDEX_FILE="$index_dir/index"
git read-tree --empty
git add -- exercises/4.9/base "$overlay"
tree=$(git write-tree)
git config user.name 'github-actions[bot]'
git config user.email '41898282+github-actions[bot]@users.noreply.github.com'

for attempt in 1 2 3; do
  if [[ "$DEPLOY_ENV" == staging ]]; then
    main=$(git ls-remote --exit-code origin refs/heads/main | cut -f1)
    if [[ "$main" != "$SOURCE_SHA" ]]; then
      echo "A newer main revision superseded this staging build."
      exit 0
    fi
  fi
  remote=$(git ls-remote origin "$ref" | cut -f1)
  if [[ -n "$remote" ]]; then
    git fetch --no-tags origin "$remote"
    if [[ "$(git rev-parse "$remote^{tree}")" == "$tree" ]]; then
      exit 0
    fi
  fi
  parents=()
  if [[ -n "$remote" ]]; then
    parents=(-p "$remote")
  fi
  revision=$(git commit-tree "$tree" "${parents[@]}" -m "Deploy Todo 4.9 $DEPLOY_ENV from $SOURCE_SHA")
  if git push origin "$revision:$ref"; then
    exit 0
  fi
  echo "Deployment branch update failed on attempt $attempt."
done

exit 1
