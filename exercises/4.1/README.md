# Exercise 4.1 — Readiness and Liveness Probes

Configure Kubernetes Readiness and Liveness probes for the Ping-pong and Log-output applications.

The objective is to ensure that each application is only considered ready when its dependencies are available.

## Architecture

The exercise runs in a local Kubernetes cluster created with k3d, using the `exercises` namespace.

- **Ping-pong** runs as a Deployment and stores its counter in PostgreSQL.
- **PostgreSQL** runs as a StatefulSet with persistent storage.
- **Log output** runs as a Deployment with two containers:
  - `log-writer` periodically writes a timestamp and UUID to a shared file.
  - `log-reader` serves the file contents, ConfigMap information, the `MESSAGE` environment variable, and the Ping-pong counter.
- **Envoy Gateway** exposes the applications through the Kubernetes Gateway API.
- **HTTPRoute** defines path-based routing and rewrites `/pingpong` to `/` before forwarding the request to Ping-pong.

Both application Services use `ClusterIP`.

## Readiness and Liveness probes

### Ping-pong

The Ping-pong application starts its HTTP server even when PostgreSQL is unavailable. It retries the database connection in the background.

It exposes two health endpoints:

- `/health/live` returns `200 OK` while the HTTP server is running.
- `/health/ready` returns `200 OK` only when a connection to PostgreSQL can be established. Otherwise, it returns `503 Service Unavailable`.

The Deployment configures:

- **Readiness probe:** `/health/ready`
- **Liveness probe:** `/health/live`

This allows the container to remain running while PostgreSQL is unavailable, without marking the Pod as ready.

### Log output

The `log-reader` container exposes `/health/ready`.

The endpoint checks whether the Ping-pong application can respond successfully to requests at `/pings`.

- Returns `200 OK` when Ping-pong is available.
- Returns `503 Service Unavailable` when Ping-pong is unavailable.

The Deployment configures a Readiness probe on `/health/ready` for the `log-reader` container.

The `log-writer` container does not require a readiness probe.

## Container images

This exercise uses:

- `fjpiedade/ping-pong:4.1`
- `fjpiedade/log-reader:4.1`
- `fjpiedade/log-writer:3.2`
- `postgres:16-alpine`

The Ping-pong and Log-reader images were updated for this exercise to implement the required health endpoints.

## Local Kubernetes environment

The exercise uses:

- Docker Desktop
- k3d
- Kubernetes through K3s
- Envoy Gateway
- Gateway API

The k3d cluster was created with two agents, a load balancer port mapping and Traefik disabled:

```bash
k3d cluster create \
  --agents 2 \
  -p 8081:80@loadbalancer \
  --port 8082:30080@agent:0 \
  --k3s-arg '--disable=traefik@server:0'
````

Install Envoy Gateway:

```
kubectl apply --server-side \
  -f https://github.com/envoyproxy/gateway/releases/download/v1.10.0/install.yaml

kubectl -n envoy-gateway-system rollout status deployment/envoy-gateway --timeout=180s
```

The `GatewayClass` is declared in `manifests/gatewayclass.yaml` and uses the Envoy Gateway controller.

## **Deployment**

The exercise is deliberately deployed in two phases to demonstrate how readiness probes behave when dependencies are unavailable.

### **1. Create the namespace**

```
kubectl apply -f exercises/4.1/namespace.yaml

kubectl get namespace exercises
```

### **2. Deploy the applications without PostgreSQL**

The main Kustomize configuration includes the applications, Services, ConfigMap, Secret and Gateway API resources. It intentionally excludes the PostgreSQL StatefulSet.

```
kubectl apply -k exercises/4.1
```

Check the Pods:

```
kubectl get pods -n exercises
```

Expected readiness:

| Pod          | READY | STATUS  |
| ------------ | ----- | ------- |
| `ping-pong`  | `0/1` | Running |
| `log-output` | `1/2` | Running |

The Ping-pong container remains running, but its readiness probe fails because PostgreSQL is not available.

The Log-reader container also remains running, but its readiness probe fails because Ping-pong cannot provide the counter endpoint.

The Log-writer container is ready, so the Log-output Pod reports `1/2`.

### **3. Deploy PostgreSQL**

Apply the separate database Kustomize configuration:

```
kubectl apply -k exercises/4.1/database
```

Wait for the Pods:

```
kubectl get pods -n exercises -w
```

Expected readiness after PostgreSQL becomes available:

| Pod          | READY | STATUS  |
| ------------ | ----- | ------- |
| `postgres-0` | `1/1` | Running |
| `ping-pong`  | `1/1` | Running |
| `log-output` | `2/2` | Running |

Once PostgreSQL is ready, Ping-pong establishes its database connection and its readiness probe succeeds.

The Log-reader can then reach Ping-pong, so its readiness probe also succeeds.

No manual restart of either application is necessary.

## **Gateway API routing**

The Gateway uses the Envoy Gateway `GatewayClass` named `eg`.

The HTTPRoute defines these paths:

| External path | Backend service  | Backend path | Purpose                                |
| ------------- | ---------------- | ------------ | -------------------------------------- |
| `/`           | `log-output-svc` | `/`          | Log output                             |
| `/pingpong`   | `ping-pong-svc`  | `/`          | Rewrite path and increment the counter |
| `/pings`      | `ping-pong-svc`  | `/pings`     | Read the counter                       |

Check the Gateway resources:

```
kubectl get gatewayclass,gateway,httproute -n exercises
```

The GatewayClass should report `Accepted=True` and the Gateway should report `Programmed=True`.

## **Verification**

The k3d load balancer exposes the Gateway on localhost port 8081.

Test the Ping-pong endpoint:

```
curl -i http://localhost:8081/pingpong
```

Expected response:

```
HTTP/1.1 200 OK

pong 1
```

Read the counter:

```
curl -i http://localhost:8081/pings
```

Test Log output:

```
curl -i http://localhost:8081/
```

The response includes the ConfigMap information, the `MESSAGE` environment variable, the log file contents and the current Ping-pong counter.

Verify that `/pingpong` increments the counter:

```
echo "Before: $(curl -s http://localhost:8081/pings)"
echo "Response: $(curl -s http://localhost:8081/pingpong)"
echo "After: $(curl -s http://localhost:8081/pings)"
```

Inspect the probe configuration and Pod conditions:

```
kubectl describe pods -n exercises
```

The Ping-pong and Log-reader containers should report `Ready: True` after their dependencies become available.

## **Cleanup**

Remove the exercise resources:

```
kubectl delete -k exercises/4.1/database
kubectl delete -k exercises/4.1
kubectl delete -f exercises/4.1/namespace.yaml
```

The k3d cluster can be deleted when no longer needed:

```
k3d cluster delete k3s-default
```

This removes the local cluster and its resources.
