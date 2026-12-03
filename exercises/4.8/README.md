# Exercise 4.8. The project, step 24

Deploy the Todo project from the `main` branch using GitOps. GitHub Actions tests and publishes the frontend, backend, generator and broadcaster images to Docker Hub with the source commit SHA. Once all four images are available, the workflow pushes one Kustomize update to `main`. Argo CD automatically reconciles that revision to the `project` namespace with pruning disabled.

## Local k3d dependencies

- Existing `project` namespace, `todo-postgres-secret` and `discord-webhook` secrets. The secrets are provisioned outside Git.
- Existing PostgreSQL and frontend image-cache PVCs. The StatefulSet and cache claim retain their original names.
- Existing Core NATS release `my-nats` in the `nats` namespace. Ensure the StatefulSet has one ready replica before starting the Todo application.
- Existing `exercises/my-gateway` with its `http` listener configured to accept HTTPRoutes from `project`. The Todo route serves `todo.localhost`, allowing Log Output to continue serving `localhost` on the same Gateway.
- The generator CronJob remains suspended during validation.

## Configure Argo CD

The [Application manifest](argocd/application.yaml) watches `exercises/4.8` on `main`. Apply it once the directory is available in the remote repository:

```sh
kubectl --context k3d-k3s-default apply -f exercises/4.8/argocd/application.yaml
kubectl --context k3d-k3s-default -n argocd get application todo-project-4-8
```

The [workflow](../../.github/workflows/todo-project-4.8.yaml) reuses the repository secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN`. The Docker Hub account must be able to push to the four `fjpiedade` repositories. GitHub Actions needs permission to push the Kustomize update to `main`.

## Verify the deployment

```sh
curl -fsS --resolve todo.localhost:8081:127.0.0.1 http://todo.localhost:8081/
curl -fsS --resolve todo.localhost:8081:127.0.0.1 http://todo.localhost:8081/todos
curl -fsS http://localhost:8081/
kubectl --context k3d-k3s-default -n project get deployment,sts,pvc,httproute
```

The local baseline was validated with the 4.6 images. The frontend and `/todos` responded through the Todo hostname, while Log Output remained accessible on the original hostname.

The 4.8 frontend displays **Todo Application — Exercise 4.8**. After publishing the exercise to `main`, check the GitHub Actions run, its Kustomize commit and the automatically synchronized Argo CD revision. Confirm the new heading at `http://todo.localhost:8081/` to distinguish the GitOps deployment from the local baseline.

## Deployment evidence

- The [workflow history](evidence/github-actions-workflow.png) and [successful run](evidence/github-actions-run.png) show the push of `02ddddf`, the four image builds and the Kustomize update.
- [Argo CD](evidence/argocd-auto-sync.png) synchronized the Kustomize commit `3c4c889` automatically. The [Applications list](evidence/argocd-applications.png) shows both 4.7 and 4.8 as **Synced** and **Healthy**.
- The [deployed frontend](evidence/todo-app-deployed.png) displays **Todo Application — Exercise 4.8**. The [original heading](evidence/todo-app-original-heading.png) provides a visual reference, and the [existing tasks](evidence/todo-app-existing-tasks.png) show data carried over from prior exercises. The post-deployment check returned HTTP 200 on `/todos` with 56 tasks.
