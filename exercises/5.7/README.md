# Exercise 5.7 — Deploy to serverless

The Ping/Pong API runs as a Knative Service. It keeps its counter in PostgreSQL so that new replicas can continue from the same value after scale-to-zero. The Log Output app remains a Kubernetes Deployment and reads the counter through the full in-cluster service name `http://pingpong.exercises.svc.cluster.local/pings`. Its readiness check is local, so it leaves Ping/Pong idle between user requests. The existing PostgreSQL-backed Ping/Pong and log writer images are reused from the earlier exercises. The local log reader image contains the readiness change and makes one counter request per page view. [Knative Deployment conversion guide](https://knative.dev/docs/serving/convert-deployment-to-knative-service/)

## Deploy

Use the k3d cluster with Knative Serving and Kourier from [exercise 5.6](../5.6/README.md), with Kourier exposed on host port 8081. From the repository root:

```sh
exercises/5.7/deploy.sh
kubectl --context k3d-k3s-default -n exercises get ksvc,revision,pvc
```

The deploy script checks the platform, builds and imports the reader image, creates the PostgreSQL Secret when needed, applies the declarative manifests with Kustomize and waits for readiness. Reruns reuse the Secret for the database PVC. The Secret password is generated locally.

## Verify

```sh
exercises/5.7/verify.sh
```

The script forwards the Log Output Service temporarily to port 18057, increments the counter through Kourier, and confirms that the Log Output shows the same value. It then waits for the Ping/Pong revision to have zero pods, sends another request and confirms the stored counter increments by one. Keep other requests paused during this test. If port 18057 is occupied, set `LOG_OUTPUT_LOCAL_PORT` to an available port before running the script.

To check manually, fetch the URL and send a request through Kourier:

```sh
url=$(kubectl --context k3d-k3s-default -n exercises get ksvc pingpong -o jsonpath='{.status.url}')
curl -fsS -H "Host: ${url#http://}" http://127.0.0.1:8081/
kubectl --context k3d-k3s-default -n exercises get pods -l serving.knative.dev/service=pingpong -w
```

The `/` endpoint increments the counter. Use `/pings` to read it. To view Log Output in a browser, run `kubectl --context k3d-k3s-default -n exercises port-forward svc/log-output-svc 18057:80` and open `http://127.0.0.1:18057/`.

## Observed results

The [validation log](evidence/validation.txt) shows that the PVC was Bound and the Knative Service was Ready. Kourier returned `pong 1` and Log Output displayed `Ping / Pongs: 1`. After the revision reached zero pods, a new request returned `pong 2`, Log Output displayed `Ping / Pongs: 2`, and the new revision pod was `2/2 Running`.

## Browser access through URLRewrite

The [Gateway API manifests](browser/gateway.yaml) put Log Output and Ping/Pong on one local origin. Envoy serves `/` through `log-output-svc`. For `/pingpong`, it replaces the path with `/` and sets the Host header to `pingpong.exercises.svc.cluster.local`, which is the stable hostname served by Kourier's internal listener. The ReferenceGrant permits the route in `exercises` to reference that Service in `kourier-system`. The Envoy Service is a ClusterIP, leaving Kourier's existing LoadBalancer on port 80. [Gateway API rewrites](https://gateway-api.sigs.k8s.io/guides/user-guides/http-redirect-rewrite/#rewrites) · [Envoy Gateway YAML installation](https://gateway.envoyproxy.io/v1.10/install/install-yaml/)

After deploying Ping/Pong and Log Output, run:

```sh
exercises/5.7/browser/deploy.sh
exercises/5.7/browser/forward.sh
```

With the forward running, open `http://127.0.0.1:18057/pingpong` to increment the counter, then `http://127.0.0.1:18057/` to see the same value in Log Output. No custom Host header is needed at the browser. Pass an available local port as the argument to `forward.sh` if 18057 is already in use.

The [browser route validation](evidence/browser-route.txt) confirms `Programmed=True`, `Accepted=True` and `ResolvedRefs=True`. A request to `/pingpong` returned `pong 7`, and the counter shown at `/` changed from 6 to 7.

The browser captures show [`/pingpong` returning `pong 8`](evidence/browser-pingpong.png) and [Log Output displaying `Ping / Pongs: 8`](evidence/browser-log-output.png) on the same origin.
