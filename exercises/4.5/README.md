# Exercise 4.5 — The project, step 22

Add a persistent `done` field and update todo completion with `PUT /todos/<id>`.

## Implementation

The Go backend stores completion in PostgreSQL. At startup it creates the table if necessary, then runs this repeatable migration:

```sql
ALTER TABLE todos ADD COLUMN IF NOT EXISTS done BOOLEAN NOT NULL DEFAULT FALSE;
```

Existing IDs and text remain unchanged. Existing and newly created tasks default to `done=false`. Restarting the backend does not reset completion state.

| Request | Behaviour |
| --- | --- |
| `GET /todos` | Returns tasks with `id`, `text`, and `done` |
| `POST /todos` | Creates a pending task; retains the 140-character limit |
| `PUT /todos/<id>` with `{"done":true}` | Marks a task as completed |
| `PUT /todos/<id>` with `{"done":false}` | Reopens a task |

PUT returns the updated task with HTTP 200. Invalid IDs or bodies return 400, an unknown task returns 404, and unsupported methods return 405. A boolean `done` is mandatory. Unknown fields and additional JSON values are rejected. SQL parameters prevent values from being interpreted as SQL.

The frontend forwards both `/todos` and `/todos/` to the backend without changing the HTTP method or body. The Gateway HTTPRoute already matches every path beneath `/`, so it requires no new route. Completed tasks remain in the list with crossed-out text and a Done indicator; Undo reopens them. The health simulation and probes from exercise 4.2 are retained.

## Images

- `fjpiedade/todo-app:4.5`
- `fjpiedade/todo-backend:4.5`
- `fjpiedade/todo-generator:2.9` (unchanged)
- `postgres:16-alpine`

```bash
docker build -t fjpiedade/todo-backend:4.5 exercises/4.5/todo-backend
docker build -t fjpiedade/todo-app:4.5 exercises/4.5/todo-app
docker push fjpiedade/todo-backend:4.5
docker push fjpiedade/todo-app:4.5
```

## Local deployment and shared Gateway

Exercises 4.4 and 4.5 have independent applications and databases. They reuse one infrastructure resource, `exercises/my-gateway`, listening on port 80. The k3d port mapping exposes it at **http://localhost:8081**. Only one exercise owns the `/` route at a time; the other exercise is stopped.

The Gateway allows HTTPRoutes from the `exercises` and `project` namespaces. The Todo HTTPRoute explicitly references `exercises/my-gateway`; its backend Service stays in `project`. No cross-namespace backend reference is used.

The 4.5 Kustomization declares both namespaces and the Gateway, so it can also be deployed without first deploying 4.4. Envoy Gateway and Gateway API must already be installed in the cluster. The GatewayClass, Gateway and `exercises` namespace are shared infrastructure: do not remove them with `kubectl delete -k exercises/4.5` or delete either namespace when switching exercises.

### Switch from 4.4 to 4.5

Check the context. Stop the previous workloads without deleting their PVCs, remove their conflicting route, then deploy 4.5:

```bash
kubectl config current-context
kubectl scale deployment/log-output rollout/ping-pong -n exercises --replicas=0
kubectl scale statefulset/postgres -n exercises --replicas=0
kubectl delete httproute my-route -n exercises --ignore-not-found
kubectl apply --dry-run=server -k exercises/4.5
kubectl apply -k exercises/4.5
kubectl scale deployment/todo-app deployment/todo-backend statefulset/todo-postgres -n project --replicas=1
kubectl rollout status statefulset/todo-postgres -n project
kubectl rollout status deployment/todo-backend -n project
kubectl rollout status deployment/todo-app -n project
kubectl wait gateway/my-gateway -n exercises --for=condition=Programmed --timeout=60s
kubectl get pods,pvc -n exercises
kubectl get pods,pvc,httproute -n project
```

On a fresh cluster, skip the scale commands for absent 4.4 workloads and create the namespaces before the server dry-run:

```bash
kubectl apply -f exercises/4.5/namespace.yaml -f exercises/4.5/shared-gateway-namespace.yaml
```

Open <http://localhost:8081>. The previous experimental `project/todo-gateway` on port 8085 has been removed; it is no longer part of this exercise.

For local testing before publishing, import the built images with `k3d image import fjpiedade/todo-app:4.5 fjpiedade/todo-backend:4.5 -c k3s-default`. The backend uses `IfNotPresent`. The frontend uses `Always` so recreating its Pod resolves the current `4.5` tag from Docker Hub. Publish the frontend image before deploying.

### Switch back to 4.4

Stop Todo workloads, retain their storage and give the root route back to 4.4:

```bash
kubectl patch cronjob todo-generator -n project --type=merge -p '{"spec":{"suspend":true}}'
kubectl scale deployment/todo-app deployment/todo-backend -n project --replicas=0
kubectl scale statefulset/todo-postgres -n project --replicas=0
kubectl delete httproute todo-route -n project --ignore-not-found
kubectl apply -f exercises/4.4/namespace.yaml
kubectl apply -k exercises/4.4/database
kubectl apply -k exercises/4.4
kubectl scale statefulset/postgres deployment/log-output rollout/ping-pong -n exercises --replicas=1
```

The explicit scale command restores replicas even when a previous scale operation has changed live state. When returning to 4.5, likewise scale its workloads to one if necessary. Reapplying 4.5 restores the Gateway's permission for the `project` namespace.

PostgreSQL PVC retention is `Retain` on scale-down. Keep both database PVCs and the Todo image-cache PVC. The 4.4 Log Output shared directory is an `emptyDir`, so its generated log file is recreated when its Pod returns; it is not persistent database storage.

### Database backup

For an existing database, take a backup before deploying a schema change:

```bash
kubectl exec -n project todo-postgres-0 -- sh -c \
  'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB"' > /tmp/todo-before-4.5.sql
```

## Verification

```bash
(cd exercises/4.5/todo-backend && go test ./...)
(cd exercises/4.5/todo-app && go test ./...)
python3 exercises/4.5/tests/api_test.py http://localhost:8081
```

The API test creates one task and verifies completion, repeated PUT, reopening, request validation, and preservation of all existing tasks. It leaves the test task completed for the persistence check.

Restart the backend and PostgreSQL, wait until both are ready, and retrieve `/todos` again. The test task must still have `done=true`:

```bash
kubectl rollout restart deployment/todo-backend -n project
kubectl rollout status deployment/todo-backend -n project
kubectl rollout restart statefulset/todo-postgres -n project
kubectl rollout status statefulset/todo-postgres -n project
curl -fsS http://localhost:8081/todos
```

## Validation results

Verified on 2026-12-01 in `k3d-k3s-default`:

- Backend validation tests and compilation passed; `go vet` passed.
- Frontend compilation and Kubernetes server dry-run passed.
- Both Docker images built and imported into k3d.
- All **47 existing tasks** retained their original IDs and text after migration and received `done=false`.
- API test created task **48**, verified complete/reopen/repeated PUT and HTTP 400/404/405 responses.
- After restarting both backend and PostgreSQL, all **48 tasks** matched the pre-restart snapshot; task 48 remained `done=true`.
- Browser buttons successfully reopened and completed the test task.
- PUT passed through Envoy Gateway, frontend proxy, backend and PostgreSQL.
- Application and database Pods were ready; both PVCs remained Bound.
- The shared `exercises/my-gateway` reported `Programmed=True`; the Todo HTTPRoute reported `Accepted=True` and `ResolvedRefs=True`.
- Exercise 4.4 workloads were scaled to zero; its PostgreSQL PVC and volume were retained.
- The Todo App was verified through the shared Gateway at `http://localhost:8081`.

Both images were published to Docker Hub for `linux/amd64`:

| Image | Published digest |
| --- | --- |
| `fjpiedade/todo-app:4.5` | `sha256:ecc3ba20fc6868e0e10e5e6d80215ff572009df9799b498be61f9b9b77e7a5ef` |
| `fjpiedade/todo-backend:4.5` | `sha256:aa38db2bc1405c398d85e727e5b27521d193c80bf02ff927372adf33153156c5` |

A compatible fresh cluster can pull these tags directly; local image import is optional. The existing todo-generator CronJob remains suspended, as it was before this exercise.
