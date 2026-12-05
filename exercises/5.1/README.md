# Exercise 5.1. DIY CRD & Controller

`DummySite` is a namespaced custom resource with a required `spec.website_url` string. The Go controller watches resources in the `dummysite` namespace through the Kubernetes API. For each resource it fetches the page once per URL, stores the HTML in a ConfigMap and reconciles an Nginx Deployment and a ClusterIP Service. The generated objects have an owner reference so Kubernetes can collect them when their DummySite is deleted.

The controller accepts public HTTP(S) sources serving HTML up to 512 KiB. It copies the HTML without downloading stylesheets, scripts, images or other assets. The served copy uses a restrictive Content Security Policy. The controller's Role is confined to the exercise namespace.

## Run on local k3d

Run these commands from the repository root:

```sh
docker build -t dummysite-controller:5.1 exercises/5.1
k3d image import dummysite-controller:5.1 -c k3s-default

kubectl --context k3d-k3s-default apply -f exercises/5.1/manifests/crd.yaml
kubectl --context k3d-k3s-default wait --for=condition=Established crd/dummysites.stable.dwk
kubectl --context k3d-k3s-default apply -f exercises/5.1/manifests/rbac.yaml
kubectl --context k3d-k3s-default apply -f exercises/5.1/manifests/controller.yaml
kubectl --context k3d-k3s-default -n dummysite rollout status deployment/dummysite-controller
kubectl --context k3d-k3s-default apply -f exercises/5.1/example/dummysite.yaml
```

## Verify

```sh
cd exercises/5.1
go test ./...
cd ../..

kubectl --context k3d-k3s-default -n dummysite get dummysite example
uid=$(kubectl --context k3d-k3s-default -n dummysite get dummysite example -o jsonpath='{.metadata.uid}')
kubectl --context k3d-k3s-default -n dummysite get configmap,deployment,service -l "stable.dwk/dummysite-uid=$uid"
kubectl --context k3d-k3s-default -n dummysite rollout status "deployment/dummy-$uid"
kubectl --context k3d-k3s-default -n dummysite port-forward "svc/dummy-$uid" 18051:80
```

Open `http://localhost:18051/` or run `curl -fsS http://localhost:18051/` from another terminal. The copy should contain **Example Domain**.

## Local validation

On 2026-12-05, applying the example created its ConfigMap, Deployment and Service. The Deployment became available, and the Service returned HTTP 200 with the title `Example Domain`. The response matched the HTML in the generated ConfigMap byte for byte. RBAC checks confirmed the controller could watch the resource and create Deployments in `dummysite`, and denied Deployment creation in `default`.

The [browser capture](evidence/example-domain.png) shows the copied page at the local port-forward endpoint.

The lab's default resolver returned NXDOMAIN for `example.com`. For this run, the controller Deployment was patched to use a pod-local DNS override. On a cluster with working DNS, the standard manifest uses the cluster resolver.
