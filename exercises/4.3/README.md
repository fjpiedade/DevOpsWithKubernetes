# Exercise 4.3 — Prometheus

## Objective

Install Prometheus using Helm, access its web interface through Kubernetes port forwarding, and execute a PromQL query to count the Pods created by StatefulSets in a specific namespace.

## Environment

This exercise was performed using the local `k3d-k3s-default` Kubernetes cluster.

| Component | Configuration |
|---|---|
| Kubernetes cluster | `k3d-k3s-default` |
| Kubernetes distribution | K3s |
| Installation method | Helm |
| Helm chart | `prometheus-community/prometheus` |
| Chart version | `31.0.0` |
| Prometheus namespace | `monitoring` |
| Helm release | `prom` |

## 1. Create the monitoring namespace

The namespace was created declaratively using `namespace.yaml`.

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: monitoring
```

Apply the manifest:

```bash
kubectl apply -f exercises/4.3/namespace.yaml
```

Verify the namespace:

```bash
kubectl get namespace monitoring
```

## 2. Install Prometheus using Helm

Add and update the Prometheus Community Helm repository:

```bash
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update
```

Install Prometheus in the `monitoring` namespace:

```bash
helm install prom prometheus-community/prometheus \
  --namespace monitoring
```

Verify the Helm release:

```bash
helm list -n monitoring
```

## 3. Verify Pods and Services

Check the Prometheus Pods:

```bash
kubectl get pods -n monitoring
```

All deployed Pods reached the `Running` state, including:

- Prometheus server
- Alertmanager
- Kube-state-metrics
- Prometheus node exporters
- Prometheus Pushgateway

List the Services:

```bash
kubectl get svc -n monitoring
```

The Prometheus server Service is:

```bash
prom-prometheus-server
```

It exposes port `80` inside the cluster.

## 4. Access the Prometheus web interface

Port forwarding was configured through the Kubernetes Service:

```bash
kubectl port-forward svc/prom-prometheus-server -n monitoring 9090:80
```

Open the following address in a browser:

[http://localhost:9090](http://localhost:9090)

This provides access to the Prometheus query interface.

## 5. Execute a PromQL query

The exercise asks for a query using the `kube_pod_info` metric to count the Pods created by StatefulSets in the Prometheus namespace.

First, the following query was used to inspect the available metrics and labels:

```promql
kube_pod_info
```

The results showed that this installation uses the namespace `monitoring`, rather than `prometheus`.

The final query was therefore adapted to the local environment:

```promql
count(kube_pod_info{namespace="monitoring", created_by_kind="StatefulSet"})
```

### **Result**

```bash
Evaluation time: 14ms
Result series: 1

{}  1
```

The result is `1`, corresponding to the following Pod:

```bash
prom-alertmanager-0
```

This Pod is managed by the StatefulSet `prom-alertmanager`.

## 6. Difference from the course example

The course example expects a result of `3` Pods in the `prometheus` namespace.

Our installation uses:

- The namespace `monitoring`.
- The Helm chart `prometheus-community/prometheus`, version `31.0.0`.
- A different set of Prometheus components and workload controllers.

Consequently, the number of Pods created by StatefulSets differs from the course example.

The query was adapted to the actual namespace and workload configuration, and successfully returned the expected count for this environment.

## Conclusion

Prometheus was successfully installed using Helm and accessed through Kubernetes Service port forwarding.

The `kube_pod_info` metric was queried using PromQL, demonstrating how to filter Kubernetes Pod information by namespace and controller kind and how to count the matching Pods.
