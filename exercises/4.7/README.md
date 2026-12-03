# Exercise 4.7 — Baby steps to GitOps

Log Output runs as a Deployment with separate reader and writer containers. Argo CD tracks `exercises/4.7` on `main`. GitHub Actions tests and publishes both images to Docker Hub, then updates their tags in the Kustomize configuration. The tags identify the source commit.

## Local k3d setup

The exercise uses the existing `exercises` namespace, Envoy Gateway, Argo Rollouts and Prometheus. The HTTPRoute attaches to `exercises/my-gateway`. The Kustomize configuration manages the route, the Log Output Deployment, the Ping-pong Rollout, the PostgreSQL StatefulSet and their supporting resources. PostgreSQL reuses the `postgres-data-postgres-0` PVC and requires an existing `postgres-secret` in `exercises`. Keep that Secret outside Git.

Install Argo CD using the [official instructions](https://argo-cd.readthedocs.io/en/stable/getting_started/). Access the UI at https://localhost:8080 through a port-forward:

```sh
kubectl -n argocd port-forward svc/argocd-server 8080:443
```

Before publishing the exercise, render and validate the working tree locally:

```sh
kubectl kustomize exercises/4.7
kubectl apply --dry-run=server -k exercises/4.7
```

On 2026-12-03, applying the rendered working tree to k3d brought Log Output, Ping-pong and PostgreSQL to Ready. The PostgreSQL PVC remained Bound. All three Gateway paths returned HTTP 200, and the Argo CD UI returned HTTP 200 through the local port-forward.

## First GitOps sync

The first sync was performed manually in the Argo CD UI with pruning disabled. The Application manifest now enables automated sync with `prune: false`.

```sh
kubectl apply -f exercises/4.7/argocd/application.yaml
kubectl -n exercises get deployment,rollout,statefulset,pvc,httproute
```

## GitHub Actions

Set the repository Actions secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN`. The Docker Hub token needs write access to `fjpiedade/log-reader` and `fjpiedade/log-writer`. The repository must allow the workflow's `GITHUB_TOKEN` to push image tag updates to `main`.

A push to `main` that changes Log Output source files starts the workflow. It also runs when its definition changes and supports manual dispatch on `main`. The workflow uses Docker Hub credentials and repository write access. Argo CD handles deployment inside the local cluster.

After a source change, verify the successful Actions run, the bot's tag update in `kustomization.yaml`, the Argo CD sync revision and the running container images. Verify the Gateway paths `/`, `/pings` and `/pingpong`.

```sh
curl -fsS http://localhost:8081/
curl -fsS http://localhost:8081/pingpong
curl -fsS http://localhost:8081/pings
kubectl -n exercises get deployment log-output -o jsonpath='{.spec.template.spec.containers[*].image}'
```

## Deployment evidence

- The [first manual sync](evidence/argocd-manual-sync.png) reached **Synced** and **Healthy** at revision `0e28cdd`.
- The [successful GitHub Actions retry](evidence/github-actions-publish.png) published both Log Output images tagged with source SHA `0e28cdd83a8af91effa001b23bba3fb9a41f4f9a` and pushed the Kustomize update in commit `5537592`.
- Argo CD recorded an automated sync of `5537592` with operation status **Succeeded**. The replacement Log Output pod was ready with both SHA-tagged images. The Gateway returned HTTP 200 on `/`, `/pingpong` and `/pings` after the rollout.
- The [workflow retry summary](evidence/github-actions-retry-summary.png) shows both images built successfully. The [Argo CD screenshot](evidence/argocd-auto-sync.png) shows the later source-change deployment synced to `6669d00`.
