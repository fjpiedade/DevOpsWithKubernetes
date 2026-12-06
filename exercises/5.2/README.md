# Exercise 5.2. Getting started with Istio service mesh

Validate Istio Ambient on the existing k3d cluster using the official Bookinfo sample and the existing Prometheus installation. Run one checkpoint at a time and record its observed results before moving on.

## 1. Inventory the cluster

```sh
kubectl config current-context
k3d cluster list
kubectl --context k3d-k3s-default version
kubectl --context k3d-k3s-default get nodes
kubectl --context k3d-k3s-default -n kube-system get deployments,daemonsets
kubectl --context k3d-k3s-default get gatewayclasses,gateway,httproute -A
kubectl --context k3d-k3s-default get crd gateways.gateway.networking.k8s.io httproutes.gateway.networking.k8s.io
```

Record the server version, node readiness, whether Traefik is running, and the existing gateways. Check the existing Gateway API CRDs before deciding whether any upgrade is required. Select the Istio version after reviewing compatibility and the [k3d prerequisites](https://istio.io/latest/docs/ambient/install/platform-prerequisites/#k3d).

Observed in `k3d-k3s-default`: k3d v5.9.0, Kubernetes server v1.35.5+k3s1, and all three nodes Ready. The `kube-system` inventory showed no Traefik Deployment or DaemonSet. Envoy GatewayClass `eg` was accepted, `exercises/my-gateway` was programmed, and `todo-production/todo-route` was present. Gateway API is already installed. Compatibility with the selected Istio release still needs checking.

## 2. Verify Prometheus

```sh
kubectl --context k3d-k3s-default -n monitoring get svc prom-prometheus-server
kubectl --context k3d-k3s-default -n monitoring get endpointslices \
  -l kubernetes.io/service-name=prom-prometheus-server \
  -o 'custom-columns=NAME:.metadata.name,READY:.endpoints[*].conditions.ready,ADDRESSES:.endpoints[*].addresses'
kubectl --context k3d-k3s-default -n monitoring port-forward svc/prom-prometheus-server 19090:80
```

Keep the port-forward open and run these checks in a second terminal:

```sh
curl -fsS -w '\nHTTP %{http_code}\n' http://127.0.0.1:19090/-/ready
curl -fsS --get --data-urlencode 'query=count by (job) (up == 1)' \
  http://127.0.0.1:19090/api/v1/query
```

Expect a ready endpoint, HTTP 200 and a successful query with at least one result. These checks cover the existing Prometheus instance. Verify Istio targets and metrics after installing Ambient and generating traffic. The expected in-cluster URL for Kiali is `http://prom-prometheus-server.monitoring.svc.cluster.local:80`.

Observed in `k3d-k3s-default`: `monitoring/prom-prometheus-server` exposed port 80 with a ready endpoint. The port-forward mapped local port 19090 to Prometheus port 9090. The readiness endpoint returned HTTP 200 and the PromQL query reported 17 healthy targets across seven jobs, including three Kubernetes nodes and three cAdvisor targets.

The Prometheus UI confirmed the result in the [table](evidence/prometheus-baseline-table.png) and showed its history in the [graph](evidence/prometheus-baseline-graph.png).

## 3. Verify the Istio CLI and preflight

The local `istioctl` client reported version `1.32.1`. The existing Gateway and HTTPRoute CRDs both served `v1` and `v1beta1`.

```sh
istioctl x precheck --context k3d-k3s-default
```

Review the precheck output before installing. For k3d with the default Flannel CNI, use the [platform-specific installation settings](https://istio.io/latest/docs/ambient/install/platform-prerequisites/#k3d).

The precheck on `k3d-k3s-default` reported no issues.

## 4. Install and verify Istio Ambient

```sh
istioctl install --context k3d-k3s-default \
  --set profile=ambient \
  --set values.global.platform=k3d

istioctl version --context k3d-k3s-default
kubectl --context k3d-k3s-default -n istio-system get deployments,daemonsets,pods -o wide
```

Verify that `istiod` is available and that the Istio CNI and ztunnel DaemonSets are ready on all three nodes before deploying Bookinfo.

The initial install timed out. Events showed that containerd expected the `istio-cni` executable at `/var/lib/rancher/k3s/data/cni`. Reapplying with `--set values.cni.cniBinDir=/var/lib/rancher/k3s/data/cni` corrected the DaemonSet mount, but an old installer pod remained in Terminating because CNI teardown also required the missing executable. Copying that executable from `docker.io/istio/install-cni:1.32.1-distroless` into the expected directory on each of the three k3d nodes unblocked the rollout. Both DaemonSets reached 3/3 ready and up to date, and istiod was 1/1 Running.

## 5. Bookinfo baseline

Bookinfo was deployed in the `bookinfo` namespace. The seven pods were Running and ready, and the Istio Gateway was Programmed. The port-forward returned HTTP 200 for `/productpage`. The [initial browser capture](evidence/bookinfo-before-ambient.png) shows that the details loaded but the reviews section reported an error. A follow-up check found three endpoints for the reviews Service on port 9080. The [subsequent capture](evidence/bookinfo-reviews-before-ambient.png) shows reviews and star ratings served by reviews-v2.

## 6. Enroll Bookinfo in Ambient

The `bookinfo` namespace was labeled `istio.io/dataplane-mode=ambient`. The ztunnel workload inventory showed HBONE for productpage, details, ratings and all three reviews versions. The ingress gateway entry showed TCP.

After enrollment, [the Bookinfo page](evidence/bookinfo-reviews-after-ambient.png) displayed book details and both reviews with red star ratings. The page identified `reviews-v3` as the serving workload.

## 7. Verify Ambient TCP telemetry

```promql
istio_tcp_connections_opened_total{destination_workload_namespace="bookinfo"}
```

The [Prometheus graph](evidence/prometheus-bookinfo-tcp.png) shows TCP connection counters exported by ztunnel. The label `connection_security_policy="mutual_tls"` identifies observed mTLS connections, including productpage to details and reviews, and reviews to ratings. Some flows appear with both source and destination reporters.

## 8. Visualize Bookinfo in Kiali

Kiali used the existing Prometheus Service at `http://prom-prometheus-server.monitoring.svc.cluster.local:80`. The console was accessed using a local port-forward on port 18053.

- [Mesh](evidence/kiali-mesh.png) shows istiod 1.32.1, ztunnel and one namespace in the Ambient data plane.
- [Traffic Graph](evidence/kiali-bookinfo-traffic.png) shows TCP traffic from the Bookinfo gateway to productpage, from productpage to details and reviews, and from reviews v2 and v3 to ratings.
- [Overview](evidence/kiali-overview.png) shows throughput for productpage-v1, reviews, details and ratings. It also flags one Istio configuration for inspection.

## 9. Verify Layer 4 authorization

Before applying the policy, the curl client in `bookinfo` received HTTP 200 from `http://productpage:9080/productpage`. Applying [productpage-ztunnel.yaml](productpage-ztunnel.yaml) created the policy that allows the Bookinfo gateway identity to reach productpage. The [browser capture](evidence/bookinfo-l4-gateway.png) shows that the page still loaded through the gateway on port 18052.

With the policy active, the same direct request from the curl client reported `HTTP 000` and exited with curl code `56` (`Recv failure: Connection reset by peer`). This confirms the direct connection was denied while the gateway path remained available.

## 10. Verify Layer 7 authorization

The `bookinfo` namespace was enrolled in the `waypoint` Gateway, which reached `Programmed=True` with class `istio-waypoint`. The [Layer 7 policy](productpage-waypoint.yaml) allows the curl service account to send GET requests to the productpage Service. With the gateway and waypoint identities allowed by the [Layer 4 policy](productpage-ztunnel.yaml), the curl client received HTTP 200 for GET and HTTP 403 for DELETE.

The gateway path also returned HTTP 200 after both authorization policies were active.

## 11. Verify weighted reviews routing

The [reviews HTTPRoute](reviews-route.yaml) attached to the reviews Service on port 9080 with weights of 90 for reviews-v1 and 10 for reviews-v2. Istio reported `Accepted=True`, `ResolvedRefs=True` and `ResolvedWaypoints=True`.

In 100 requests to productpage from the curl client, 93 responses identified reviews-v1 and 7 identified reviews-v2. Every response identified a version, and none identified reviews-v3. The observed 93/7 split is consistent with the configured 90/10 weights.

The Kiali [Services view](evidence/kiali-routing-services.png) and [browser capture](evidence/kiali-routing-services-browser.png) show the route associated with the two backend Services. The [traffic graph](evidence/kiali-routing-graph.png) and [overview](evidence/kiali-routing-overview.png) show HTTP telemetry in a five-minute window. The overview includes productpage errors within that window.

## 12. Inspect the final configuration in Kiali

The [Istio Config view](evidence/kiali-final-istio-config.png) shows green configuration checks for both Gateways, both HTTPRoutes and both authorization policies in Bookinfo. The [full Workloads view](evidence/kiali-final-workloads.png) identifies the waypoint as an L7 proxy and displays a health warning for the ingress gateway. The [Bookinfo](evidence/kiali-bookinfo-workloads.png), [Istio system](evidence/kiali-istio-workloads.png) and [monitoring](evidence/kiali-monitoring-workloads.png) captures show the corresponding workloads in more detail.

## Validation checklist

- [x] Install the CLI and Ambient profile for k3d. Check that istiod, Istio CNI and ztunnel are ready. [Installation guide](https://istio.io/latest/docs/ambient/getting-started/)
- [x] Deploy Bookinfo in a dedicated namespace and validate its Gateway and `/productpage` over a port-forward. [Bookinfo guide](https://istio.io/latest/docs/ambient/getting-started/deploy-sample-app/)
- [x] Verify Bookinfo enrollment in ztunnel, confirm TCP metrics in Prometheus and visualize the traffic in Kiali. [Security and visualization guide](https://istio.io/latest/docs/ambient/getting-started/secure-and-visualize/)
- [x] Verify Layer 4 and Layer 7 authorization using the Bookinfo gateway, curl client and waypoint.
- [x] Apply the weighted reviews route and verify the split with 100 requests.
- [x] Record the results and add captures to `evidence/`.

The guide was followed through traffic management. Cleanup is pending.
