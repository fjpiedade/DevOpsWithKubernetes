# Exercise 5.4 — Wikipedia with init and sidecar

The Deployment runs in the existing `exercises` namespace. Its three containers share an `emptyDir` for the HTML. The volume survives individual container restarts and starts empty in a new Pod. [Kubernetes volumes](https://kubernetes.io/docs/concepts/storage/volumes/#emptydir)

1. The `seed` init container downloads the English Wikipedia Kubernetes article to `index.html`. It must exit successfully before nginx starts.
2. The `refresh` native sidecar is declared under `initContainers` with `restartPolicy: Always`. It runs alongside nginx and chooses a fresh delay between 300 and 900 seconds inclusive before each request to `Special:Random`. [Kubernetes sidecar containers](https://kubernetes.io/docs/concepts/workloads/pods/sidecar-containers/)
3. Both downloaders follow HTTPS redirects and write to a temporary file in the shared volume. They replace `index.html` only after a successful, nonempty download. A failed refresh preserves the page already being served.
4. nginx mounts the volume read-only at `/usr/share/nginx/html`. The Service exposes port 80. The HTML is a snapshot of the fetched page. Relative links and assets may require Wikipedia's original site.

## Deploy and verify

From the repository root:

```sh
kubectl --context k3d-k3s-default apply -k exercises/5.4
kubectl --context k3d-k3s-default -n exercises \
  rollout status deployment/wikipedia-5-4
kubectl --context k3d-k3s-default -n exercises \
  port-forward svc/wikipedia-5-4 18056:80
```

With the port-forward running, check the page title and watch the sidecar log:

```sh
curl -fsS http://127.0.0.1:18056/ | grep -o '<title>[^<]*</title>'
kubectl --context k3d-k3s-default -n exercises logs deployment/wikipedia-5-4 -c seed
kubectl --context k3d-k3s-default -n exercises logs -f deployment/wikipedia-5-4 -c refresh
```

The initial title should be `Kubernetes - Wikipedia`. Once the sidecar logs a newly published article URL, repeat the curl command to confirm nginx serves the replacement.

## Observed in k3d

- The [container lifecycle](evidence/container-lifecycle.txt) shows that the seed finished with exit code 0 before nginx started. The [first response](evidence/initial-page.txt) had the title `Kubernetes - Wikipedia`.
- The sidecar selected 508 seconds for its first interval and followed the random URL to the Bromopentane article. The [refresh evidence](evidence/sidecar-refresh.txt) shows that nginx served `Bromopentane - Wikipedia` from the same Pod with zero nginx restarts.
