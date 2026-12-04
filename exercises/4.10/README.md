# Exercise 4.10. The project, the grande finale

This repository holds the Todo source code, container builds, tests and the [GitHub Actions workflow](../../.github/workflows/todo-project-4.10.yaml). The [configuration repository](https://github.com/fjpiedade/DevOpsWithKubernetes-v1) holds the shared Kubernetes base, both Kustomize overlays and the declarative Argo CD Applications.

A push to `main` publishes staging images. A push of a `todo-v*` tag promotes its exact source commit to production. After publishing all four images, the workflow commits the selected overlay's SHA tags to `main` in the configuration repository. The Argo CD Applications reconcile their respective paths from that repository. The workflow's `GITOPS_CONFIG_TOKEN` grants write access to the configuration repository. Docker Hub credentials are used for image publishing.

The migration reuses the 4.9 Applications, namespaces, PVCs and Gateway. Production is available at `http://localhost:8081/`. Staging is accessed with a port-forward to `todo-staging/svc/todo-app-svc` on local port 18081. Staging logs events and has no backup CronJob. Production retains Discord forwarding and its database backups. Kubernetes Secrets are provisioned outside Git.
