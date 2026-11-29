# Exercise 4.2 – The Project: Health Checks and Application Recovery

## Objective

Create Kubernetes health probes and health-check endpoints for the Todo application to ensure that the application is working correctly and connected to its database.

The exercise also introduces a way to simulate an application failure using a button in the frontend. Kubernetes detects the failure through the liveness probe and automatically restarts the unhealthy container.

## Application Architecture

The application consists of the following components:

- **todo-app:** Go frontend serving the Todo application and forwarding requests to the backend.
- **todo-backend:** Go API responsible for Todo operations and database communication.
- **todo-postgres:** PostgreSQL database running as a StatefulSet.
- **todo-generator:** Kubernetes CronJob that periodically creates Todo entries.

The application runs locally on a k3d Kubernetes cluster and is exposed through Envoy Gateway using the Kubernetes Gateway API.

### Docker Images

The application images used in this exercise are:

| Component | Image |
|---|---|
| Frontend | `fjpiedade/todo-app:4.2` |
| Backend | `fjpiedade/todo-backend:4.2` |
| Todo generator | `fjpiedade/todo-generator:2.9` |
| PostgreSQL | `postgres:16-alpine` |

## Health Check Endpoints

The backend exposes three endpoints related to application health:

| Endpoint | Purpose | Successful response |
|---|---|---|
| `/healthz` | Checks whether the application is healthy | HTTP 200 |
| `/readyz` | Checks whether PostgreSQL is reachable | HTTP 200 |
| `/break` | Simulates an application failure (POST only) | HTTP 200 |

### Liveness Endpoint – `/healthz`

The liveness endpoint checks an internal health flag.

When the application is healthy, it returns HTTP 200.

When the failure simulation is triggered, the health flag is set to `false` and the endpoint returns HTTP 500.

Kubernetes uses this endpoint to determine whether the backend container needs to be restarted.

### Readiness Endpoint – `/readyz`

The readiness endpoint checks the database connection by executing a PostgreSQL ping using `db.PingContext()`.

If the database is reachable, it returns HTTP 200.

If PostgreSQL is unavailable, it returns HTTP 503.

This ensures that the backend is only considered ready to receive traffic when its database connection is working.

### Failure Simulation Endpoint – `/break`

The `/break` endpoint accepts POST requests.

When called, it sets the application's internal health flag to `false`, simulating an application failure.

The endpoint is exposed through the frontend reverse proxy and is triggered by the **Break the app** button in the user interface.

## Kubernetes Probes

The backend Deployment defines three Kubernetes probes.

### Startup Probe

```yaml
startupProbe:
  httpGet:
    path: /healthz
    port: http
  periodSeconds: 5
  timeoutSeconds: 3
  failureThreshold: 24
```

The startup probe allows the backend to complete its startup before Kubernetes begins checking liveness and readiness.

### **Readiness Probe**

```yaml
readinessProbe:
  httpGet:
    path: /readyz
    port: http
  initialDelaySeconds: 5
  periodSeconds: 5
  timeoutSeconds: 3
  failureThreshold: 1
```

The readiness probe checks whether the backend can communicate with PostgreSQL.

If the database becomes unavailable, the backend is marked as not ready and Kubernetes stops sending it traffic through its Service.

### **Liveness Probe**

```yaml
livenessProbe:
  httpGet:
    path: /healthz
    port: http
  initialDelaySeconds: 10
  periodSeconds: 5
  timeoutSeconds: 3
  failureThreshold: 1
```

The liveness probe checks whether the backend application is still healthy.

If the endpoint returns HTTP 500, Kubernetes considers the container unhealthy and restarts it.

## **Simulating an Application Failure**

The frontend includes an **Application health** section with a **Break the app** button.

When the button is pressed:

1. The frontend sends a POST request to `/break`.
2. The backend sets its internal health flag to `false`.
3. The `/healthz` endpoint starts returning HTTP 500.
4. The liveness probe detects the failure.
5. Kubernetes restarts the backend container.
6. The backend reconnects to PostgreSQL and starts serving requests again.
7. The health endpoint returns HTTP 200 and the application becomes healthy.

The frontend displays the following failure message:

**System Failure**

The Todo App is currently unhealthy. Please wait for recovery.

The button is disabled after a successful failure request to avoid triggering repeated failures while Kubernetes is recovering the backend.

### **Important Kubernetes Behaviour**

A liveness probe failure causes Kubernetes to restart the affected container inside its existing Pod. It does not necessarily create a new Pod.

In this exercise, the Deployment continues to maintain one backend replica, while Kubernetes restarts the unhealthy container.

## **Deployment**

The exercise is deployed to the local k3d cluster.

Apply the namespace:

```bash
kubectl apply -f exercises/4.2/namespace.yaml
```

Validate the manifests against the Kubernetes API:

```bash
kubectl apply --dry-run=server -k exercises/4.2
```

Deploy the application:

```bash
kubectl apply -k exercises/4.2
```

Check the application pods:

```bash
kubectl get pods -n project
```

Check the Gateway and HTTPRoute:

```bash
kubectl get gateway,gatewayclass,httproute -n project
kubectl get gatewayclass
```

The Gateway should become programmed and the HTTPRoute should be accepted.

The application is available locally at:

```http
http://localhost:8081/
```

## **Testing Application Recovery**

The failure simulation was tested through the application interface.

After pressing **Break the app**, the backend container was restarted by Kubernetes.

The restart was verified with:

```bash
kubectl get pods -n project
```

The backend pod showed one restart:

```text
NAME                             READY   STATUS    RESTARTS
todo-backend-5845d46cf4-lw87t    1/1     Running   1
```

The backend logs confirmed that the application reconnected to PostgreSQL and started listening again:

```bash
kubectl logs deployment/todo-backend -n project
```

The application was also tested after recovery by retrieving the Todo entries:

```bash
curl http://localhost:8081/todos
```

The request returned HTTP 200 and the previously created Todo entries, confirming that the backend was operational again.

## **Final Verification**

The following checks were completed successfully:

- All application pods reached the Running and Ready states.
- PostgreSQL StatefulSet became ready.
- Both persistent volume claims were Bound.
- GatewayClass was accepted by Envoy Gateway.
- Gateway became programmed and received an address.
- HTTPRoute was accepted and its references were resolved.
- The frontend was accessible through the local Gateway.
- Todo entries could be created and retrieved.
- The failure simulation caused the backend container to restart.
- The backend reconnected to PostgreSQL and recovered successfully.

## **Result**

The Todo application now has startup, readiness and liveness probes.

The readiness probe verifies database connectivity, while the liveness probe detects simulated application failures and triggers an automatic container restart.

The recovery process was successfully tested on the local k3d cluster using Envoy Gateway.