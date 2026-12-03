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

Once `main` contains the exercise, apply the Application and sync it manually in the Argo CD UI.

```sh
kubectl apply -f exercises/4.7/argocd/application.yaml
kubectl -n exercises get deployment,rollout,statefulset,pvc,httproute
```

After the manual sync is healthy, enable automated sync with pruning disabled by adding this under `spec` in the Application and applying it again:

```yaml
syncPolicy:
  automated:
    prune: false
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
