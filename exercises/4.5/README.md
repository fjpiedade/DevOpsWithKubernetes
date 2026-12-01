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

## Local deployment

Use the existing k3d cluster with Envoy Gateway and Gateway API installed. Check the context before applying resources:

```bash
kubectl config current-context
kubectl apply -f exercises/4.5/namespace.yaml
kubectl apply --dry-run=server -k exercises/4.5
kubectl apply -k exercises/4.5
kubectl rollout status statefulset/todo-postgres -n project
kubectl rollout status deployment/todo-backend -n project
kubectl rollout status deployment/todo-app -n project
kubectl get pods,pvc,gateway,httproute -n project
```

Reuse the existing PostgreSQL PVC. Do not delete the PVC or cluster when validating persistence. For an existing database, take a backup before deploying the new backend:

```bash
kubectl exec -n project todo-postgres-0 -- sh -c \
  'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB"' > /tmp/todo-before-4.5.sql
```

For direct access through the frontend Service:

```bash
kubectl port-forward -n project service/todo-app-svc 18081:80
```

Open <http://localhost:18081>. The Todo Gateway listens on port **8085**, allowing the exercise 4.4 Gateway to retain port 80. To test through Envoy:

```bash
kubectl get svc -n envoy-gateway-system -l gateway.envoyproxy.io/owning-gateway-namespace=project
kubectl port-forward -n envoy-gateway-system service/envoy-project-todo-gateway-73c0b17b 18085:8085
```

Open <http://localhost:18085>. Use the Service name returned by the first command if it differs.

For local testing before publishing, import the built images with `k3d image import fjpiedade/todo-app:4.5 fjpiedade/todo-backend:4.5 -c k3s-default`. Deployments use `IfNotPresent` so imported images can be used.

## Verification

```bash
(cd exercises/4.5/todo-backend && go test ./...)
(cd exercises/4.5/todo-app && go test ./...)
python3 exercises/4.5/tests/api_test.py http://localhost:18081
```

The API test creates one task and verifies completion, repeated PUT, reopening, request validation, and preservation of all existing tasks. It leaves the test task completed for the persistence check.

Restart the backend and PostgreSQL, wait until both are ready, and retrieve `/todos` again. The test task must still have `done=true`:

```bash
kubectl rollout restart deployment/todo-backend -n project
kubectl rollout status deployment/todo-backend -n project
kubectl rollout restart statefulset/todo-postgres -n project
kubectl rollout status statefulset/todo-postgres -n project
curl -fsS http://localhost:18081/todos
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
- Gateway reported `Programmed=True`; HTTPRoute reported `Accepted=True` and `ResolvedRefs=True`.

Docker Hub publication is pending explicit approval. The existing todo-generator CronJob remains suspended, as it was before this exercise.
