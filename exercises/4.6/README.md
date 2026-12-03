# Exercise 4.6. The project, step 23 – NATS Messaging and Discord Broadcaster

Publish Todo creation and update events through Core NATS and forward them to Discord with a separate Go broadcaster. Six broadcaster replicas share one queue group, so each published message is routed to one available member of the group.

## Architecture

```text
Browser → shared Gateway → todo-app → todo-backend → PostgreSQL
                                           │
                                           └→ Core NATS → broadcaster × 6 → Discord Incoming Webhook
                                                 │
                                                 └→ exporter → existing Prometheus
```

| Component | Configuration |
| --- | --- |
| Base | Exercise 4.5, including Mark done, reopening, health probes and centred Break the app button |
| Environment | Local k3d, context `k3d-k3s-default` |
| Publisher | Go `todo-backend` |
| Subjects | `todos.created`, `todos.updated` |
| Subscribers | Six Go `broadcaster` replicas |
| Queue group | `todo-broadcasters` on both subjects |
| Messaging | Core NATS, no JetStream, installed using Helm chart `nats/nats` 2.15.3 |
| External destination | Discord Incoming Webhook |
| Secret | `project/discord-webhook`, key `DISCORD_WEBHOOK_URL` |
| Deployment | Kustomize, namespace `project` |
| Gateway | Shared `exercises/my-gateway` |
| Application URL | http://localhost:8081 |

## Delivery semantics

After a successful INSERT or UPDATE, the backend publishes one JSON event:

```json
{
  "event_id": "unique-random-event-id",
  "type": "todos.updated",
  "occurred_at": "2026-12-02T22:00:00Z",
  "todo": {
    "id": 48,
    "text": "Learn NATS",
    "done": true
  }
}
```

Failed validation and nonexistent task updates do not publish events. Each successful PUT is a separate update event, including repeated PUT requests. The ID identifies the event, not the task.

Both subscriptions use:

```go
QueueSubscribe(subject, "todo-broadcasters", ...)
```

NATS chooses one available member of that queue for each message. Adding replicas distributes work instead of broadcasting the same event to every Pod.

Core NATS provides **at-most-once delivery**.

This exercise deliberately has no outbox, JetStream, replay or retry queue.

A successful database write remains successful if NATS is unavailable. The backend logs a dropped or uncertain notification.

Reconnect buffering is disabled.

A successful NATS flush confirms communication with the NATS server, not Discord delivery.

Messages can be lost when subscribers are absent or services fail, as permitted by the exercise.

The broadcaster makes **one HTTP attempt** per delivery. It does not retry timeouts, HTTP 429 responses or HTTP 5xx responses, since an ambiguous response could mean Discord already accepted the message.

Queue groups prevent the same publication from being distributed to every replica during normal operation. This is not an end-to-end exactly-once guarantee.

Discord requests use:

- `content`
- `allowed_mentions: {"parse": []}`
- `wait=true`

User task text cannot trigger mentions.

Logs identify the event ID, subject, Pod and result but never print the webhook URL or HTTP error objects containing it.

HTTP redirects are not followed.

Subscriber readiness depends on NATS connectivity, and shutdown drains subscriptions before exit.

## Preserve existing resources

The 4.6 application replaces the running 4.5 Deployments in the same `project` namespace and reuses their PostgreSQL and image-cache PVCs.

The 4.5 source directory is retained unchanged.

Exercise 4.4 remains stopped with its database PVC preserved.

Do not delete namespaces, PVCs or the shared Gateway when switching exercises.

Before deploying a changed backend, save a database backup outside the repository:

```bash
mkdir -p "$HOME/kubernetes/backups"

kubectl --context k3d-k3s-default exec -n project todo-postgres-0 -- sh -c \
  'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB"' \
  > "$HOME/kubernetes/backups/todo-before-4.6.sql"

chmod 600 "$HOME/kubernetes/backups/todo-before-4.6.sql"

ls -lh "$HOME/kubernetes/backups/todo-before-4.6.sql"
```

The generator remains explicitly suspended during validation so tests send only intentional Discord messages.

## Install NATS with Helm

```bash
helm repo add nats https://nats-io.github.io/k8s/helm/charts/

helm repo update nats

helm upgrade --install my-nats nats/nats --version 2.15.3 \
  --namespace nats \
  --create-namespace \
  --values exercises/4.6/helm/nats-values.yaml \
  --wait

kubectl get pods,svc -n nats
```

The server is reachable at:

```text
nats://my-nats.nats.svc.cluster.local:4222
```

JetStream is disabled, so NATS does not allocate persistent message storage.

The Prometheus exporter is enabled and exposes metrics on port 7777.

## Configure Discord privately

Create an Incoming Webhook in the intended Discord channel.

Do not paste its URL into chat, repository files, command arguments, screenshots or logs.

Run the provided helper in your own terminal:

```bash
python3 exercises/4.6/scripts/configure-discord-secret.py
```

It prompts with hidden input and passes the Secret to kubectl via stdin.

Server-side apply avoids a last-applied annotation containing the URL.

No URL is printed or stored in a file.

The Deployment references the existing Secret. Kustomize does not generate or contain its value.

Confirm the Secret:

```bash
kubectl get secret discord-webhook -n project
```

Confirm the key without displaying its value:

```bash
kubectl get secret discord-webhook -n project \
  -o go-template='{{range $key, $value := .data}}{{$key}}{{"\n"}}{{end}}'
```

Expected key:

```text
DISCORD_WEBHOOK_URL
```

On a fresh cluster, create the namespace before creating the Secret:

```bash
kubectl apply -f exercises/4.6/namespace.yaml
```

## Images and deployment

### Published Docker images

| Image | Purpose |
| --- | --- |
| `fjpiedade/todo-app:4.6` | Preserved frontend from 4.5 |
| `fjpiedade/todo-backend:4.6` | PostgreSQL API and NATS publisher |
| `fjpiedade/broadcaster:4.6` | Queue subscriber and Discord sender |

All three images were published to Docker Hub and verified for `linux/amd64`.

### Build and publish

```bash
docker build -t fjpiedade/todo-app:4.6 exercises/4.6/todo-app

docker build -t fjpiedade/todo-backend:4.6 exercises/4.6/todo-backend

docker build -t fjpiedade/broadcaster:4.6 exercises/4.6/broadcaster

docker push fjpiedade/todo-app:4.6

docker push fjpiedade/todo-backend:4.6

docker push fjpiedade/broadcaster:4.6
```

### Deploy the broadcaster first

Configure the Discord Secret and start NATS before deploying the application.

Start the subscribers before the updated publisher because Core NATS does not retain messages for late subscribers.

```bash
kubectl apply --dry-run=server \
  -f exercises/4.6/manifests/broadcaster-deployment.yaml

kubectl apply \
  -f exercises/4.6/manifests/broadcaster-deployment.yaml

kubectl rollout status deployment/broadcaster \
  -n project --timeout=180s
```

Verify all six replicas:

```bash
kubectl get pods -n project -l app=broadcaster -o wide
```

Verify their subscriptions:

```bash
kubectl logs -n project -l app=broadcaster \
  --all-containers=true \
  --prefix=true \
  --tail=20 \
  --max-log-requests=6
```

All six broadcasters should report:

```text
queue=todo-broadcasters status=subscribed
```

### Deploy the complete application

```bash
kubectl apply --dry-run=server -k exercises/4.6

kubectl apply -k exercises/4.6

kubectl rollout status deployment/broadcaster \
  -n project --timeout=180s

kubectl rollout status deployment/todo-backend \
  -n project --timeout=180s

kubectl rollout status deployment/todo-app \
  -n project --timeout=180s

kubectl get deployments,statefulsets,pods,pvc,cronjobs -n project
```

Verify the deployed images:

```bash
kubectl get deployments -n project \
  -o custom-columns='NAME:.metadata.name,IMAGE:.spec.template.spec.containers[*].image,DESIRED:.spec.replicas,READY:.status.readyReplicas'
```

Observed result:

```text
NAME           IMAGE                        DESIRED   READY
broadcaster    fjpiedade/broadcaster:4.6    6         6
todo-app       fjpiedade/todo-app:4.6       1         1
todo-backend   fjpiedade/todo-backend:4.6   1         1
```

Open the application:

http://localhost:8081

## Tests

### Unit tests and static analysis

```bash
(
  cd exercises/4.6/todo-backend &&
  go test -count=1 -v ./... &&
  go vet ./...
)

(
  cd exercises/4.6/broadcaster &&
  go test -count=1 -v ./... &&
  go vet ./...
)

(
  cd exercises/4.6/todo-app &&
  go test -count=1 -v ./... &&
  go vet ./...
)
```

The tests cover:

- Invalid Todo updates.
- Discord payload formatting.
- Disabled Discord mentions.
- Invalid event rejection.
- Webhook URL validation.
- No retries after HTTP 429 or 5xx responses.
- Protection against webhook credential exposure in transport errors.

The optional database integration test requires additional database configuration and was not rerun during the final validation.

### Real NATS integration tests

Start a local port-forward:

```bash
kubectl port-forward -n nats service/my-nats 14222:4222
```

If an equivalent port-forward is already running, reuse it.

In another terminal, test the publisher:

```bash
(
  cd exercises/4.6/todo-backend &&
  NATS_TEST_URL=nats://localhost:14222 \
    go test -count=1 -run '^TestPublishTodoEvent$' -v
)
```

The publisher integration test verifies:

- Event publication through a real NATS server.
- JSON payload fields.
- Todo completion state.
- Unique event IDs.
- Event timestamps.

Test six queue subscribers:

```bash
(
  cd exercises/4.6/broadcaster &&
  NATS_TEST_URL=nats://localhost:14222 \
    go test -count=1 -run '^TestSixSubscribers$' -v
)
```

This test creates six queue subscribers, publishes 60 uniquely identified events on an isolated test subject, and verifies one webhook request for each event using a local HTTP receiver.

No real Discord messages are sent by this integration test.

Observed result:

```text
60 events delivered once each across 6 workers
--- PASS: TestSixSubscribers (0.29s)
PASS
```

### Automated Discord delivery test

For the deployed six-replica test with actual Discord delivery:

```bash
python3 exercises/4.6/scripts/verify-delivery.py
```

This sends **12 real Discord messages** by creating six synthetic tasks and marking each done.

Requests are spaced out to reduce the risk of exceeding the shared Discord webhook rate limit.

The script:

- Verifies that six broadcaster replicas are Ready.
- Creates six synthetic Todo tasks.
- Marks each task as done.
- Submits an invalid update and expects HTTP 400.
- Compares publisher event IDs with successful broadcaster delivery logs.
- Detects missing events.
- Detects duplicate deliveries.
- Verifies that existing tasks remain unchanged.
- Verifies that all six new tasks are completed.

The six test tasks remain in PostgreSQL.

Work is randomly distributed. Not every small test batch must use all six replicas.

## Monitor NATS without replacing Prometheus configuration

The NATS Helm configuration enables the exporter:

```yaml
promExporter:
  enabled: true
```

The NATS Pod contains the following annotations:

```yaml
prometheus.io/path: "/metrics"
prometheus.io/port: "7777"
prometheus.io/scrape: "true"
```

These annotations activate the existing Prometheus `kubernetes-pods` discovery job.

No Helm upgrade or ConfigMap replacement of the existing `prom` release is required.

Existing alerting, Kubernetes metrics and scrape jobs are retained.

Start a local port-forward:

```bash
kubectl port-forward -n monitoring \
  service/prom-prometheus-server 19090:80
```

If an equivalent port-forward is already running, reuse it.

Open the Prometheus UI:

http://localhost:19090

Execute the following queries individually.

### Query 1 — NATS exporter availability

```promql
up{job="kubernetes-pods",namespace="nats",pod="my-nats-0"}
```

Expected result:

```text
1
```

The job is `kubernetes-pods`, not `nats`, because this setup reuses discovery instead of replacing existing values with a static scrape configuration.

### Query 2 — Active NATS connections

```promql
sum(nats_varz_connections{namespace="nats"})
```

Expected application connections:

- Six broadcaster connections.
- One backend connection.
- Seven active connections in total.

### Query 3 — Incoming messages per second

```promql
sum(rate(nats_varz_in_msgs{namespace="nats"}[5m]))
```

### Query 4 — Outgoing messages per second

```promql
sum(rate(nats_varz_out_msgs{namespace="nats"}[5m]))
```

### Query 5 — Incoming bytes per second

```promql
sum(rate(nats_varz_in_bytes{namespace="nats"}[5m]))
```

### Query 6 — Outgoing bytes per second

```promql
sum(rate(nats_varz_out_bytes{namespace="nats"}[5m]))
```

For the traffic queries, select the Graph tab and a one-hour time range.

The rate queries calculate average rates over a five-minute moving window.

Prometheus may display an informational naming notice because the NATS metric names do not use conventional counter suffixes.

This notice does not prevent the queries from executing.

## Roll back to 4.5

```bash
kubectl scale deployment/broadcaster \
  -n project --replicas=0

kubectl apply -k exercises/4.5
```

Keep the PVCs.

NATS may remain installed for reuse. Removing it is optional and unrelated to the PostgreSQL data.

The 4.5 backend does not publish NATS events.

## Validation record

Validation completed on December 2–3, 2026.

### Kubernetes deployment

| Component | Result |
| --- | --- |
| NATS | 3/3 containers Running |
| Broadcaster | 6/6 replicas Ready |
| Todo frontend | 1/1 Ready |
| Todo backend | 1/1 Ready |
| PostgreSQL | 1/1 Ready |
| Persistent volume claims | Both Bound |
| Shared Gateway | Programmed |
| Application HTTP status | 200 |
| Existing tasks after deployment | 49 preserved |
| Todo generator | Suspended during validation |

All three application images were published to Docker Hub and verified for `linux/amd64`.

Kubernetes server-side dry-run and deployment succeeded.

All six broadcasters subscribed to the same NATS queue group.

The Todo application was also verified visually through the browser.

### Unit and integration test results

| Test | Result |
| --- | --- |
| Backend unit tests | PASS |
| Broadcaster unit tests | PASS |
| Backend Go vet | PASS |
| Broadcaster Go vet | PASS |
| Frontend compilation and Go vet | PASS |
| Real NATS publisher integration | PASS |
| Real NATS six-subscriber integration | PASS |
| Optional database integration | Not rerun |

The real NATS integration test delivered 60 events through six subscribers to a local HTTP receiver, with zero observed duplicates.

### Manual Discord integration test

Todo #50 was created and subsequently marked as done through the browser.

Task text:

```text
Exercise 4.6 - Discord integration test
```

| Operation | Subject | Result |
| --- | --- | --- |
| Create | todos.created | Delivered, HTTP 200 |
| Mark done | todos.updated | Delivered, HTTP 200 |

Both events had distinct event IDs.

Publisher logs, broadcaster logs and Discord notifications were matched.

Creation event:

```text
event_id=70372cb94da90c5b08d2fe750453e24d
subject=todos.created
todo_id=50
status=published
```

Update event:

```text
event_id=4744eaca6f5c360375e5c88cb1e3d20e
subject=todos.updated
todo_id=50
status=published
```

Two different broadcaster Pods processed the events:

| Event | Broadcaster Pod |
| --- | --- |
| todos.created | broadcaster-d7d96d6fc-b4jls |
| todos.updated | broadcaster-d7d96d6fc-w7499 |

Both deliveries returned HTTP 200.

PostgreSQL confirmed that Todo #50 had `done=true`.

### Automated six-replica delivery test

Executed on December 2, 2026, at 23:53:26 UTC.

```bash
python3 exercises/4.6/scripts/verify-delivery.py
```

Observed result:

```json
{
  "checked_at": "2026-12-02T23:53:26Z",
  "ready_replicas": 6,
  "published": 12,
  "delivered": 12,
  "duplicates": 0,
  "workers_used": 6,
  "created_todo_ids": [
    51,
    52,
    53,
    54,
    55,
    56
  ],
  "original_tasks_preserved": 50
}
```

| Metric | Result |
| --- | --- |
| Ready broadcaster replicas | 6 |
| Published events | 12 |
| Delivered events | 12 |
| Missing events | 0 |
| Duplicate deliveries | 0 |
| Broadcaster replicas used | 6 |
| New Todo tasks | 6 |
| Existing tasks preserved | 50 |
| Observed delivery success | 100% |

All six deployed broadcaster replicas participated.

Each of the 12 published events was delivered once during the observed test.

The invalid update returned HTTP 400 without an additional published event for the test tasks.

All 50 tasks present before the automated test were preserved, including the manual test task.

Together, the manual and automated tests produced 14 real Discord notifications.

The successful test demonstrates queue-group load distribution without observed duplicate delivery.

It does not establish an end-to-end exactly-once guarantee.

### Discord notification evidence

The following screenshot shows the real Discord notifications generated by the manual and automated integration tests.

Both creation and update events are visible, including their unique event IDs and Todo completion states.

![Discord notifications](screenshots/discord-notification.png)

### Prometheus monitoring results

All six PromQL queries were successfully executed.

| Metric | Observed result |
| --- | --- |
| NATS exporter availability | 1 throughout the observed hour |
| Active NATS connections | 7 |
| Incoming messages per second | Peak approximately 0.25 |
| Outgoing messages per second | Peak approximately 0.26 |
| Incoming bytes per second | Peak approximately 25 |
| Outgoing bytes per second | Peak approximately 25 |

The connection graph shows the transition from zero to six connections when the broadcasters started, followed by seven connections after the backend deployment.

The seven application connections remained stable throughout the remaining observed period.

Traffic peaks correspond to the NATS integration tests and the automated Discord delivery test.

The first significant traffic period occurred approximately between 23:41 and 23:45.

The second significant traffic period occurred approximately between 23:54 and 23:58.

The existing Prometheus installation was reused without a Helm upgrade or configuration replacement.

#### NATS exporter availability

The exporter remained available throughout the observed one-hour interval.

![NATS exporter availability](screenshots/prometheus-nats-up.png)

#### Active NATS connections

The graph shows six broadcaster connections followed by the additional backend connection.

![NATS connections](screenshots/prometheus-nats-connections.png)

#### NATS message activity

The graph shows the messaging activity generated during the integration tests.

![NATS message activity](screenshots/prometheus-nats-messages.png)

### Data preservation

A PostgreSQL backup was saved outside the Git repository:

```text
$HOME/kubernetes/backups/todo-before-4.6.sql
```

The backup was created successfully. Restoration was not tested.

| Stage | Todo count |
| --- | --- |
| Before deployment | 49 |
| After deployment | 49 |
| After manual Discord test | 50 |
| After automated Discord test | 56 |

The final count of 56 is derived from the verified preservation of the 50 existing tasks and the six newly created tasks.

All 49 original tasks were retained after deployment.

Seven additional tasks were created during validation.

Both existing PVCs remained Bound.

No database or namespace deletion was required.

### Security

The Discord webhook credentials were configured through hidden input and stored in a Kubernetes Secret.

The application references the Secret through `secretKeyRef`.

The webhook URL is not required in repository files.

Discord mentions are explicitly disabled.

HTTP redirects are disabled.

Transport errors are handled without logging the webhook URL.

The PostgreSQL backup is stored outside the Git repository.

### Limitations

Core NATS provides at-most-once delivery without persistent message storage.

The implementation does not use:

- JetStream.
- Persistent message queues.
- Transactional outbox.
- Application-level retries.
- Persistent event deduplication.

Notifications may be lost if NATS, the broadcaster or Discord is unavailable.

A successful database write is not rolled back because of a notification failure.

Queue groups distribute each publication to one available group member, but they do not provide an end-to-end exactly-once guarantee.

Discord notifications may arrive in a different order from publication because multiple broadcaster replicas process events concurrently.

The observed delivery success of 100% applies to the completed validation tests and is not a guarantee of future delivery.

These trade-offs are consistent with the exercise requirements, which permit occasional message loss during service failures.

## Final result

The exercise requirements were implemented and validated:

- Todo creation and update events published through NATS.
- Separate Go broadcaster forwarding events to Discord.
- Six broadcaster replicas sharing a single queue group.
- All six replicas participated in the real Discord delivery test.
- No duplicate notifications observed during validation.
- Existing application functionality and data preserved.
- NATS metrics collected by the existing Prometheus installation.
- Discord webhook credentials managed through a Kubernetes Secret.

Implementation and functional validation completed successfully.

## References

- [DevOps with Kubernetes](https://devopswithkubernetes.com/)
- [NATS queue groups](https://docs.nats.io/learn/core-nats/queue-groups)
- [Official NATS Helm chart](https://github.com/nats-io/k8s/tree/main/helm/charts/nats)
- [Discord Webhook API](https://github.com/discord/discord-api-docs/blob/main/developers/resources/webhook.mdx)
- [Prometheus documentation](https://prometheus.io/docs/)
- [Kubernetes Secrets](https://kubernetes.io/docs/concepts/configuration/secret/)