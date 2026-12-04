#!/usr/bin/env bash
set -euo pipefail

case "$DEPLOY_ENV" in
  staging|production) ;;
  *) echo "Unexpected deployment environment: $DEPLOY_ENV" >&2; exit 1 ;;
esac
test "$(git -C source rev-parse HEAD)" = "$SOURCE_SHA"

source_repo="$PWD/source"
cd config
overlay="overlays/$DEPLOY_ENV"
git config user.name 'github-actions[bot]'
git config user.email '41898282+github-actions[bot]@users.noreply.github.com'

for attempt in 1 2 3; do
  if [[ "$DEPLOY_ENV" == staging ]]; then
    main=$(git -C "$source_repo" ls-remote --exit-code origin refs/heads/main | cut -f1)
    if [[ "$main" != "$SOURCE_SHA" ]]; then
      echo "A newer main revision superseded this staging build."
      exit 0
    fi
  fi
  git fetch --no-tags origin refs/heads/main
  git reset --hard FETCH_HEAD
  (
    cd "$overlay"
    kustomize edit set image \
      "fjpiedade/broadcaster=fjpiedade/broadcaster:$SOURCE_SHA" \
      "fjpiedade/todo-app=fjpiedade/todo-app:$SOURCE_SHA" \
      "fjpiedade/todo-backend=fjpiedade/todo-backend:$SOURCE_SHA" \
      "fjpiedade/todo-generator=fjpiedade/todo-generator:$SOURCE_SHA"
    kustomize build . >/dev/null
  )
  git add -- "$overlay/kustomization.yaml"
  if git diff --cached --quiet; then
    exit 0
  fi
  git commit -m "Deploy Todo 4.10 $DEPLOY_ENV from $SOURCE_SHA"
  if git push origin HEAD:refs/heads/main; then
    exit 0
  fi
  echo "Configuration update failed on attempt $attempt."
done

exit 1
