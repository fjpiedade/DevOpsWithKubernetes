# Exercise 5.6 — Trying serverless

Knative Serving turns an HTTP container into an addressable service with immutable revisions, request-driven scaling and configurable traffic routing. This exercise deploys a stateless sample, verifies idle scale-to-zero and scale-up under load, then splits requests equally between two revisions. Knative Eventing is outside the exercise scope.

## Resume an existing installation

Run these checks before reapplying manifests:

```sh
kubectl --context k3d-k3s-default get nodes
kubectl --context k3d-k3s-default -n knative-serving get deployments,job
kubectl --context k3d-k3s-default -n kourier-system get deployments,svc
kubectl --context k3d-k3s-default -n default get ksvc,revision
kubectl --context k3d-k3s-default -n default get ksvc hello \
  -o jsonpath='{range .status.traffic[*]}{.revisionName}{" "}{.percent}{"%\n"}{end}'
```

If both revisions already have 50% traffic, use the HTTP command in step 3 to check the running service. Repeat it with fresh connections to see both greetings. To check idle scaling, stop making requests and watch `kubectl --context k3d-k3s-default -n default get pods -l serving.knative.dev/service=hello -w`. Once all pods are gone, make another HTTP request to check that the service wakes. If the HTTP request fails, check whether the Serving and Kourier deployments are Available and inspect recent pod events. A previously Ready Knative Service can still show that status while ingress is recovering.

## 1. Create the k3d cluster for a fresh run

[k3d.yaml](k3d.yaml) declares one server, two agents, K3s v1.35.5, Traefik disabled and the course's port mappings. Port 8081 exposes the Kourier LoadBalancer. The port 8082 mapping is retained from the course example. Kubernetes 1.35 meets the minimum for Knative 1.24. [Knative 1.24 release](https://knative.dev/blog/releases/announcing-knative-v1-24-release/)

The previous cluster was removed after confirmation. The command below assumes the name `k3s-default` is available. The recreated cluster was created with CLI flags that match this file.

```sh
k3d cluster create --config exercises/5.6/k3d.yaml
kubectl --context k3d-k3s-default get nodes
kubectl --context k3d-k3s-default get --raw=/readyz
```

## 2. Install Serving, Kourier and Magic DNS

From the repository root, apply the upstream manifests in dependency order. The installer uses Serving 1.24.1 and Kourier 1.24.2 with a [ConfigMap patch](config-network.patch.yaml) to select Kourier. [Serving YAML installation](https://knative.dev/docs/install/yaml-install/serving/install-serving-with-yaml/)

```sh
exercises/5.6/install.sh
kubectl --context k3d-k3s-default -n knative-serving get pods,job
kubectl --context k3d-k3s-default -n kourier-system get pods,svc
kubectl --context k3d-k3s-default -n knative-serving get cm config-domain
```

The installer applies the Serving CRDs before the controllers, selects Kourier in `config-network` and waits for the deployments. The official `default-domain` job uses the Kourier LoadBalancer address to configure an `sslip.io` suffix. If the job waits for an address, inspect the Kourier Service and ServiceLB pod events. If a Knative pod restarts, inspect its previous logs with `kubectl logs --previous` in the relevant namespace.

## 3. Deploy and verify

```sh
kubectl --context k3d-k3s-default apply -f exercises/5.6/hello.yaml
kubectl --context k3d-k3s-default wait --for=condition=Ready ksvc/hello --timeout=180s
kubectl --context k3d-k3s-default get ksvc,revision
```

Run the following from the repository root with v1 receiving all traffic. The verification script finishes by applying the v2 manifest and leaves the service at 50/50.

```sh
url=$(kubectl --context k3d-k3s-default get ksvc hello -o jsonpath='{.status.url}')
curl -fsS -H "Host: ${url#http://}" http://127.0.0.1:8081/
set -o pipefail
exercises/5.6/verify.sh
```

The host port published by k3d reaches Kourier. The HTTP Host header selects the Knative Service. The verification script starts from a fresh v1 deployment, confirms the v1 response, stops sending requests until the deployment scales to zero, then confirms a request wakes it. It generates concurrent HTTP traffic and checks that more than one replica becomes ready. Finally it applies the 50/50 manifest, prints the routing status and counts both greetings over 100 requests. The observed proportions can vary around the configured weights. The low concurrency target makes scale-up visible under local test traffic, and the maximum of six caps the sample workload. [First service](https://knative.dev/docs/getting-started/first-service/) · [Autoscaling](https://knative.dev/docs/getting-started/first-autoscale/) · [Traffic splitting](https://knative.dev/docs/getting-started/first-traffic-split/)

## Observed results

- [Installation](evidence/installation.txt) shows three Ready Kubernetes nodes, all Serving and Kourier deployments available, the Kourier LoadBalancer on ports 80 and 443, and the Magic DNS job complete.
- The [traffic test](evidence/validation.txt) shows the initial `Hello World!` response, a peak of six ready v1 replicas under concurrent requests, and 53 v1 plus 47 v2 responses under the configured 50/50 split.
- The [idle test](evidence/scale-to-zero.txt) shows both revisions at zero pods before a successful request through Kourier.

## Manual retest after resuming the cluster

Ten sequential requests through Kourier returned three `Hello World!` responses, six `Hello Knative!` responses and one HTTP 503. During the retest, two new pods for each revision reached `2/2 Running` with zero restarts. This confirms both revisions started and served requests. The intermittent 503 remains unresolved. Earlier failed requests returned `No route to host` from the gateway.
