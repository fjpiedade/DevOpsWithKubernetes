# Exercise 4.10. The project, the grande finale

This repository holds the Todo source code, container builds, tests and the [GitHub Actions workflow](../../.github/workflows/todo-project-4.10.yaml). The [configuration repository](https://github.com/fjpiedade/DevOpsWithKubernetes-v1) holds the shared Kubernetes base, both Kustomize overlays and the declarative Argo CD Applications.

A push to `main` publishes staging images. A push of a `todo-v*` tag promotes its exact source commit to production. After publishing all four images, the workflow commits the selected overlay's SHA tags to `main` in the configuration repository. The Argo CD Applications reconcile their respective paths from that repository. The workflow's `GITOPS_CONFIG_TOKEN` grants write access to the configuration repository. Docker Hub credentials are used for image publishing.

The migration reuses the 4.9 Applications, namespaces, PVCs and Gateway. Production is available at `http://localhost:8081/`. Staging is accessed with a port-forward to `todo-staging/svc/todo-app-svc` on local port 18081. Staging logs events and has no backup CronJob. Production retains Discord forwarding and its database backups. Kubernetes Secrets are provisioned outside Git.

## Deployment verification

- The initial configuration commit `c4a321c` rendered the same manifests as the 4.9 deployment branches. Both existing Applications switched to the configuration repository and remained **Synced** and **Healthy**. The PVCs stayed bound.
- The [push to main](https://github.com/fjpiedade/DevOpsWithKubernetes/actions/runs/47322321299) built the four images for source commit `b25e531` and wrote [configuration commit `8826a28`](https://github.com/fjpiedade/DevOpsWithKubernetes-v1/commit/8826a28cb00cdbd64ef6aa8c45c89c4e69cc2205). Argo CD deployed the new images to staging while production still used `bec2eac`.
- Tag `todo-v0.2.0` triggered the [promotion workflow](https://github.com/fjpiedade/DevOpsWithKubernetes/actions/runs/47323196313). It updated only the production overlay in [configuration commit `1aeb07e`](https://github.com/fjpiedade/DevOpsWithKubernetes-v1/commit/1aeb07e7bd28e09506370c842ac28bfcdf9dbb80), which Argo CD synchronized automatically. Both environments declared the four `b25e531` image tags. The production frontend and `/todos` returned HTTP 200.

## Manual verification

1. In the [source repository history](evidence/source-commits.png), locate source commit `b25e531` and its six successful checks. Then open the [configuration repository](evidence/config-repository.png) and its [commit history](evidence/config-commits.png). The workflow wrote separate overlay updates for staging and production, both referencing that source commit. In Argo CD, both Applications should show the configuration repository as their source and be **Synced** and **Healthy**.
2. Open staging through the port-forward and production through the Gateway. Create a distinct test Todo in each environment, mark it done and reload the page to verify persistence. The staging [before](evidence/staging-before.png) and [after](evidence/staging-after.png) captures show its completed test Todo. The production [before](evidence/production-before.png) and [after](evidence/production-after.png) captures show its two separate test Todos.
3. Check the broadcaster logs. Staging logged `todos.created` and `todos.updated`. Production reported HTTP 200 delivery for both created events and the updated event. Their event IDs matched the [Discord notifications](evidence/discord-production.png).
