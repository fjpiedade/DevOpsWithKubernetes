# Exercise 4.9. The project, step 25

The Todo project uses one Kustomize base and two overlays. Each environment has its own PostgreSQL, NATS and cache. Production uses the existing Gateway at `http://localhost:8081`. Staging is accessed through a port-forward.

| Environment | Namespace | Broadcaster | Database backup |
| --- | --- | --- | --- |
| Staging | `todo-staging` | Logs the NATS events | Omitted |
| Production | `todo-production` | Forwards events to Discord | Daily `pg_dump` on a dedicated PVC |

Provision `todo-postgres-secret` in both namespaces and `discord-webhook` in production outside Argo CD. The shared Gateway listener must allow `todo-production` before the production HTTPRoute can attach.

```sh
kubectl kustomize exercises/4.9/overlays/staging
kubectl kustomize exercises/4.9/overlays/production
```

## Switch the shared Gateway to 4.9

Once production is ready, disable auto-sync on the old Argo CD Applications before scaling down their workloads. Suspend any active Todo CronJobs and remove the old HTTPRoutes from the cluster. Keep the namespaces, Secrets and PVCs for future exercises. If the old Apps are needed again, restore the Gateway allowlist and re-enable their sync policies.

Apply the one-time [Gateway patch](bootstrap/shared-gateway.patch.json) to admit only `todo-production` on the existing HTTP listener. Its JSON Patch tests verify the expected listener and current namespace allowlist before replacing it. The production overlay supplies the catch-all HTTPRoute, so the existing `http://localhost:8081/` address serves the Todo App.

```sh
kubectl --context k3d-k3s-default -n exercises patch gateway my-gateway \
  --type=json --patch-file exercises/4.9/bootstrap/shared-gateway.patch.json

curl -fsS http://localhost:8081/
```

Staging has no Gateway route. To open it locally, forward the staging frontend service and visit `http://localhost:18081/`.

```sh
kubectl --context k3d-k3s-default -n todo-staging port-forward svc/todo-app-svc 18081:80
```

## GitOps publishing

The [workflow](../../.github/workflows/todo-project-4.9.yaml) builds four images from the triggering SHA. A push to `main` publishes staging manifests to `todo-4-9-staging`. A `todo-v*` tag publishes its exact commit to `todo-4-9-production`. A newer push can supersede an in-flight staging build. Both branches contain the common base and the selected overlay with the four SHA tags.

Apply the declarative Applications after the corresponding branches exist and the Secrets have been provisioned.

## Deployment evidence

- The initial push to `main` triggered the [staging workflow](evidence/actions-initial-staging.png). The [initial frontend](evidence/staging-original-title.png) shows the inherited title and the test Todo. The [Applications list before promotion](evidence/argocd-before-promotion.png) shows staging synchronized before production was created.
- The title change in `bec2eac` reached staging automatically at revision `271737c`. The [staging sync](evidence/argocd-staging.png) and [updated frontend](evidence/staging-frontend.png) confirm the rollout. The broadcaster logged the test event, and staging had no backup CronJob or Discord Secret.
- Tag `todo-v0.1.0` triggered the [production workflow](evidence/actions-production-tag.png) for the same source commit. The [production sync](evidence/argocd-production.png) shows revision `e9c9cef` and the successful backup verification Job. The [production frontend](evidence/production-frontend.png) shows the generic title and the separate, initially empty database.
- The [Applications list after cutover](evidence/argocd-after-cutover.png) shows both 4.9 environments synchronized. The older Applications are intentionally out of sync after their workloads were stopped and their routes removed.

Production's HTTPRoute has no hostname filter. Both `localhost:8081` and `todo.localhost:8081` reach the same `todo-production/todo-app-svc` backend if they resolve to the local Gateway. Staging is accessed separately through the port-forward.
