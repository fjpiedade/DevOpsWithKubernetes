# Exercise 5.3 — Log App, the Service Mesh Edition

The Log App retains its log writer, ConfigMap and Ping/Pong counter. Its reader makes an HTTP GET to `http://greeter-svc/` and adds the response to the output. Both greeter deployments use the same Go binary and set a distinct greeting through `GREETING`.

The resources run in the existing `exercises` namespace. The Log App and greeter pods opt into Ambient via their pod template labels. Only the `greeter-svc` Service selects the waypoint. The Log App uses a separate Istio Gateway and reads `ping-pong-svc-5-3`, a dedicated deployment of the file-backed Ping/Pong from exercise 2.5. [Istio workload enrollment](https://istio.io/latest/docs/ambient/usage/add-workloads/)

## Build and deploy v1

From the repository root, with the 5.2 Istio installation in place:

```sh
exercises/5.3/build-images.sh
kubectl --context k3d-k3s-default apply \
  -f exercises/5.3/waypoint.yaml \
  -f exercises/5.3/greeter-v1.yaml \
  -f exercises/5.3/ping-pong.yaml \
  -f exercises/5.3/log-output.yaml \
  -f exercises/5.3/gateway.yaml
kubectl --context k3d-k3s-default -n exercises rollout status deployment/log-output-5-3
kubectl --context k3d-k3s-default -n exercises wait --for=condition=Programmed \
  gateway/log-output-5-3 gateway/greeter-waypoint
kubectl --context k3d-k3s-default -n exercises port-forward svc/log-output-5-3-istio 18054:80
```

The build script compiles for the k3d nodes' architecture and imports the four images into the cluster. Run `curl -fsS http://127.0.0.1:18054/` in a second terminal and look for the log, counter and v1 greeting. Choose a different local port if 18054 is already in use.

## Add v2 and weighted routing

```sh
kubectl --context k3d-k3s-default apply -f exercises/5.3/greeter-v2.yaml
kubectl --context k3d-k3s-default -n exercises rollout status deployment/greeter-v2
kubectl --context k3d-k3s-default apply -f exercises/5.3/greeter-route.yaml
kubectl --context k3d-k3s-default -n exercises describe httproute greeter
```

The route attaches to `greeter-svc` and sends traffic to `greeter-svc-v1` and `greeter-svc-v2` with weights of 75 and 25. Each version-specific Service selects its own pod version. The route should be accepted and resolve its backends and waypoint. [Istio weighted routing](https://istio.io/latest/docs/ambient/getting-started/manage-traffic/)

Generate requests through the Log App and count the greeting versions. In Kiali, use **Traffic Graph**, select `exercises`, enable waypoint traffic in **Traffic** and use **Versioned app graph** to inspect the two greeter versions.

```sh
exercises/5.3/verify-split.sh http://127.0.0.1:18054/ 100
```

## Cluster validation

- The Log App and both greeters appear with HBONE in the [ztunnel inventory](evidence/ambient-workloads.txt).
- With only v1 deployed, the [gateway response](evidence/baseline.txt) showed the log, configuration, Ping/Pong counter and v1 greeting.
- Istio reported [Accepted, ResolvedRefs and ResolvedWaypoints](evidence/route-status.txt) as True for the greeter route.
- The [100-request sample](evidence/traffic-split.txt) returned 80 v1 greetings and 20 v2 greetings. The configured weights are 75/25 and individual samples can vary.

- The [Kiali waypoint graph](evidence/kiali-waypoint-graph.txt) reports HTTP 200 and mTLS on both greeter branches. The [Prometheus waypoint counters](evidence/prometheus-waypoint.json) include both destination versions. These telemetry snapshots cover a different window from the 100-request sample.

The old Ping/Pong Service in the shared namespace had no active backends. The exercise therefore runs its own file-backed Ping/Pong with an `emptyDir` for the counter. The counter resets when that pod is replaced.


## Kiali screenshots

- The [traffic graph](evidence/kiali-traffic-graph.png) and [earlier graph](evidence/kiali-traffic-graph-earlier.png) show the Log App reaching both greeter versions and the dedicated Ping/Pong Service. Kiali reports 100% inbound HTTP success for the selected windows.
- [Istio Config](evidence/kiali-istio-config.png) shows green checks for the two 5.3 Gateways and two HTTPRoutes. It also shows a warning on the pre-existing `my-gateway`.
- [Services](evidence/kiali-services.png) shows the waypoint label on `greeter-svc` and the route references on the two version-specific Services.
- [Workloads](evidence/kiali-workloads.png) and [Applications](evidence/kiali-applications.png) show both greeter versions, the Log App and the exercise's Ping/Pong running in `exercises`. [Overview](evidence/kiali-overview.png) shows service latency, throughput and 0% recorded errors for both greeter backends in its selected window.
