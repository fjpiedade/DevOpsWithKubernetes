# Exercise 4.4 — Your Canary

Implement a Canary deployment for the Ping-pong application using Argo Rollouts and Prometheus.

The objective is to monitor the CPU usage of all containers in the namespace and automatically abort an application update when the CPU usage rate exceeds a configured threshold within a five-minute analysis period.

## Architecture

The exercise runs in a local Kubernetes cluster created with k3d, using the `exercises` namespace.

- **Ping-pong** runs as an Argo Rollout instead of a Kubernetes Deployment.
- **PostgreSQL** runs as a StatefulSet with persistent storage.
- **Log output** runs as a Deployment with two containers.
- **Envoy Gateway** exposes the applications through the Kubernetes Gateway API.
- **Prometheus** collects Kubernetes container CPU metrics.
- **Argo Rollouts** manages Canary deployments and automated analysis.
- **AnalysisTemplate** defines the CPU metric, threshold and evaluation conditions.

The readiness and liveness probes implemented in exercise 4.1 are preserved.

## Container images

This exercise uses:

- `fjpiedade/ping-pong:4.1`
- `fjpiedade/log-reader:4.1`
- `fjpiedade/log-writer:3.2`
- `postgres:16-alpine`

No application source code or container image changes are required.

New Rollout revisions are created by modifying annotations in the Pod template.

## Local Kubernetes environment

The exercise uses:

- Docker Desktop
- k3d
- Kubernetes through K3s
- Envoy Gateway
- Gateway API
- Helm
- Prometheus
- Argo Rollouts
- kubectl Argo Rollouts plugin

The Prometheus installation from exercise 4.3 is reused.

Prometheus runs in the `monitoring` namespace and Argo Rollouts runs in the `argo-rollouts` namespace.

The Todo application was temporarily stopped to release the external Gateway access. Its namespace and persistent volumes were preserved.

## Install Argo Rollouts

Add the Argo Helm repository:

```bash
helm repo add argo https://argoproj.github.io/argo-helm
helm repo update
```

Install Argo Rollouts:

```bash
helm install argo-rollouts argo/argo-rollouts \
  --version 2.43.12 \
  --namespace argo-rollouts \
  --create-namespace
```

Verify the installation:

```bash
kubectl get pods -n argo-rollouts
kubectl get crd | grep argoproj.io
```

Install the kubectl Argo Rollouts plugin on macOS:

```bash
brew install argoproj/tap/kubectl-argo-rollouts
```

Verify the plugin:

```bash
kubectl argo rollouts version
```

## Canary deployment strategy

The Ping-pong Deployment is replaced by a Rollout defined in:

`manifests/ping-pong-rollout.yaml`

The Rollout uses the following Canary strategy:

```yaml
strategy:
  canary:
    maxSurge: 1
    maxUnavailable: 0
    steps:
      - setWeight: 50
      - analysis:
          templates:
            - templateName: cpu-usage
      - setWeight: 100
```

During an update, the stable and Canary replicas coexist.

The Canary revision receives an approximate 50% share through replica-based distribution while the analysis is running.

If the analysis succeeds, the Canary revision is promoted to stable and the previous ReplicaSet is scaled down.

If the analysis fails, Argo Rollouts aborts the update and preserves the stable revision.

## Prometheus CPU metric

The AnalysisTemplate queries the total CPU usage rate of application containers in the `exercises` namespace:

```promql
sum(
  rate(container_cpu_usage_seconds_total{
    namespace="exercises",
    container!="",
    container!="POD"
  }[5m])
)
```

The query excludes empty container labels and infrastructure POD containers.

The result represents CPU usage in cores.

For example:

- `0.1` cores = 100 millicores.
- `0.0001` cores = 0.1 millicores.

Access the Prometheus web interface:

```bash
kubectl port-forward svc/prom-prometheus-server \
  -n monitoring 9090:80
```

Open:

http://localhost:9090

The observed CPU usage before the Canary tests was approximately 15 millicores, with a peak of approximately 23 millicores.

Based on these observations, 100 millicores was selected as the normal threshold for this exercise.

## AnalysisTemplate

The AnalysisTemplate is defined in:

`manifests/analysistemplate.yaml`

```yaml
apiVersion: argoproj.io/v1alpha1
kind: AnalysisTemplate
metadata:
  name: cpu-usage
  namespace: exercises
spec:
  metrics:
    - name: namespace-cpu-usage
      initialDelay: 1m
      interval: 1m
      count: 5
      failureLimit: 0
      successCondition: len(result) == 1 && result[0] <= 0.1
      failureCondition: len(result) != 1 || result[0] > 0.1
      provider:
        prometheus:
          address: http://prom-prometheus-server.monitoring.svc.cluster.local:80
          query: |
            sum(
              rate(container_cpu_usage_seconds_total{
                namespace="exercises",
                container!="",
                container!="POD"
              }[5m])
            )
```

### Analysis configuration

| Parameter | Value |
| --- | --- |
| CPU threshold | 100 millicores |
| Initial delay | 1 minute |
| Measurement interval | 1 minute |
| Measurement count | 5 |
| Failure limit | 0 |
| Analysis duration | 5 minutes |
| Prometheus rate window | 5 minutes |

The first measurement is performed after one minute.

If all five measurements succeed, the update is promoted.

If any measurement fails, the analysis fails immediately because `failureLimit` is set to zero.

CPU usage is evaluated through periodic measurements using a five-minute rolling rate, rather than continuous monitoring of instantaneous CPU spikes.

## Deployment

### 1. Create the namespace

```bash
kubectl apply -f exercises/4.4/namespace.yaml
```

### 2. Validate the manifests

```bash
kubectl apply --dry-run=server -k exercises/4.4
kubectl apply --dry-run=server -k exercises/4.4/database
```

### 3. Deploy the applications and database

```bash
kubectl apply -k exercises/4.4
kubectl apply -k exercises/4.4/database
```

### 4. Verify the resources

```bash
kubectl get pods -n exercises
kubectl get pvc -n exercises
kubectl get analysistemplate -n exercises
kubectl argo rollouts get rollout ping-pong -n exercises
kubectl get gateway,httproute -n exercises
```

The initial Rollout becomes stable without executing the Canary analysis because there is no previous revision to compare against.

The initial deployment was verified with the following results:

| Component | Status |
| --- | --- |
| Ping-pong | 1/1 Running |
| Log-output | 2/2 Running |
| PostgreSQL | 1/1 Running |
| Rollout | Healthy |
| Stable revision | 1 |
| Gateway | Programmed=True |

## Test 1 — Successful Canary deployment

The first test uses the normal CPU threshold of 100 millicores.

Create a new Rollout revision:

```bash
kubectl patch rollout ping-pong -n exercises \
  --type=merge \
  -p '{"spec":{"template":{"metadata":{"annotations":{"canary-test":"success"}}}}}'
```

Monitor the Rollout:

```bash
kubectl argo rollouts get rollout ping-pong \
  -n exercises --watch
```

During the analysis, both the stable and Canary replicas were running and ready.

The Rollout reported:

- Stable revision: 1.
- Canary revision: 2.
- Canary weight: 50%.
- Available replicas: 2.
- AnalysisRun: Running.

### Analysis results

The following measurements were recorded on December 1, 2026:

| Measurement | Time (UTC) | CPU (cores) | CPU (millicores) | Result |
| --- | --- | --- | --- | --- |
| 1 | 16:38:44 | 0.017051 | 17.05 | Successful |
| 2 | 16:39:44 | 0.017221 | 17.22 | Successful |
| 3 | 16:40:44 | 0.016495 | 16.50 | Successful |
| 4 | 16:41:44 | 0.016271 | 16.27 | Successful |
| 5 | 16:42:44 | 0.019632 | 19.63 | Successful |

The average CPU usage was approximately 17.33 millicores.

All five measurements remained below the configured threshold of 100 millicores.

Inspect the AnalysisRun:

```bash
kubectl get analysisrun ping-pong-8659497c8c-2-1 \
  -n exercises -o yaml
```

Final result:

| Parameter | Result |
| --- | --- |
| AnalysisRun | Successful |
| Successful measurements | 5 |
| Failed measurements | 0 |
| Analysis duration | 5 minutes |
| Rollout | Healthy |
| Stable revision | 2 |
| Previous ReplicaSet | ScaledDown |
| Canary weight | 100% |

Revision 2 was automatically promoted to stable.

## Test 2 — Failed Canary deployment

The second test demonstrates that an application update is rejected when the CPU threshold is set too low.

Temporarily reduce the threshold to 0.0001 CPU cores (0.1 millicores):

```bash
kubectl patch analysistemplate cpu-usage -n exercises \
  --type=json \
  -p='[
    {
      "op": "replace",
      "path": "/spec/metrics/0/successCondition",
      "value": "len(result) == 1 && result[0] <= 0.0001"
    },
    {
      "op": "replace",
      "path": "/spec/metrics/0/failureCondition",
      "value": "len(result) != 1 || result[0] > 0.0001"
    }
  ]'
```

The original AnalysisTemplate manifest remains unchanged.

Create another Rollout revision:

```bash
kubectl patch rollout ping-pong -n exercises \
  --type=merge \
  -p '{"spec":{"template":{"metadata":{"annotations":{"canary-test":"failure"}}}}}'
```

Monitor the Rollout:

```bash
kubectl argo rollouts get rollout ping-pong \
  -n exercises --watch
```

### Analysis results

The AnalysisRun started at 16:55:27 UTC on December 1, 2026.

The first measurement was performed at 16:56:27 UTC.

| Parameter | Result |
| --- | --- |
| CPU threshold | 0.0001 cores |
| Measured CPU usage | 0.012627645 cores |
| CPU threshold in millicores | 0.1m |
| Measured CPU in millicores | 12.63m |
| Successful measurements | 0 |
| Failed measurements | 1 |
| Analysis duration | 60 seconds |
| AnalysisRun | Failed |
| Rollout | Degraded |
| Canary revision | 3 |
| Stable revision | 2 |
| Canary weight | 0% |

The measured CPU usage exceeded the configured threshold by approximately 126 times.

Argo Rollouts reported:

```text
RolloutAborted: Rollout aborted update to revision 3:
Step-based analysis phase error/failed:
Metric "namespace-cpu-usage" assessed Failed
due to failed (1) > failureLimit (0)
```

Inspect the failed AnalysisRun:

```bash
kubectl get analysisrun ping-pong-84cc46c8-3-1 \
  -n exercises -o yaml
```

Revision 3 was automatically rejected and its ReplicaSet was scaled down.

Revision 2 remained stable and available without requiring manual intervention.

## Gateway API routing

The Gateway uses the Envoy Gateway `GatewayClass` named `eg`.

The HTTPRoute defines the following paths:

| External path | Backend service | Backend path | Purpose |
| --- | --- | --- | --- |
| `/` | `log-output-svc` | `/` | Log output |
| `/pingpong` | `ping-pong-svc` | `/` | Increment the counter |
| `/pings` | `ping-pong-svc` | `/pings` | Read the counter |

The k3d load balancer exposes the Gateway on localhost port 8081.

## Application availability after the aborted update

Verify the Pods and AnalysisRuns:

```bash
kubectl get pods -n exercises
kubectl get analysisrun -n exercises
```

All application Pods remained running and ready, with no container restarts.

Test the application endpoints:

```bash
curl -i http://localhost:8081/
curl -i http://localhost:8081/pingpong
curl -i http://localhost:8081/pings
```

Results:

| Endpoint | HTTP status |
| --- | --- |
| `/` | 200 OK |
| `/pingpong` | 200 OK |
| `/pings` | 200 OK |

The Ping-pong counter continued to operate correctly after the failed update.

## Restore the normal configuration

Restore the original CPU threshold using the preserved manifest:

```bash
kubectl apply -f exercises/4.4/manifests/analysistemplate.yaml
```

Restore the desired Rollout configuration to the previously successful revision:

```bash
kubectl argo rollouts undo ping-pong \
  -n exercises --to-revision=2
```

This manual undo restores the desired Pod template after the automatic abort has already been demonstrated.

Argo Rollouts automatically preserved the stable application during the failed update, but did not automatically revert the desired Rollout specification.

Verify the final state:

```bash
kubectl argo rollouts get rollout ping-pong -n exercises
kubectl get pods -n exercises
kubectl get analysisrun -n exercises
```

The Rollout returned to `Healthy` as revision 4, reusing the stable ReplicaSet from revision 2.

Both AnalysisRuns were preserved.

## Summary of results

| Parameter | Successful test | Failed test |
| --- | --- | --- |
| Candidate revision | 2 | 3 |
| CPU threshold | 100m | 0.1m |
| Successful measurements | 5 | 0 |
| Failed measurements | 0 | 1 |
| Analysis duration | 5 minutes | 1 minute |
| AnalysisRun | Successful | Failed |
| Update | Promoted | Aborted |
| Stable revision after analysis | 2 | 2 |
| Test result | PASS | PASS |

## Conclusion

The Ping-pong application was successfully configured to use Argo Rollouts with a Prometheus-based Canary analysis.

The AnalysisTemplate monitors the aggregated CPU usage rate of containers in the `exercises` namespace.

The successful test demonstrated automatic promotion after five successful measurements.

The failed test demonstrated that an excessively low CPU threshold prevents the application update and automatically preserves the previous stable revision.

Both tests were performed using Pod template annotation changes while retaining the same container image.

The application remained operational after the rejected update, fulfilling the requirements of exercise 4.4.

## References

- [Argo Rollouts](https://argoproj.github.io/argo-rollouts/)
- [Argo Rollouts Analysis](https://argoproj.github.io/argo-rollouts/features/analysis/)
- [Argo Rollouts Canary Strategy](https://argoproj.github.io/argo-rollouts/features/canary/)
- [Prometheus Querying Functions](https://prometheus.io/docs/prometheus/latest/querying/functions/)
- [Kubernetes Gateway API](https://gateway-api.sigs.k8s.io/)
