# Exercise 5.8 — CNCF Landscape

Blue marks technologies I used directly, in the course or outside it. Orange marks dependencies I used indirectly. Where a project fits both, I mark it blue once. [CNCF Landscape](https://landscape.cncf.io/)

## Direct use in the course · blue

| Project | Where I used it |
| --- | --- |
| Kubernetes, k3s and GKE | Ran Kubernetes locally with k3d and k3s. Deployed the Todo app to GKE in Part 3. |
| Go | Wrote course applications in Go, including Ping/Pong and the DummySite controller in 5.1. |
| Docker Hub and GitHub Actions | Published application images and automated build and deployment updates in exercises 4.7–4.10. |
| Traefik and Envoy Gateway | Exposed early applications with Traefik. Configured Gateway API routes with Envoy Gateway in 3.3–3.4 and 5.7. |
| PostgreSQL | Stored application data and preserved the Ping/Pong counter across Knative scale-to-zero in 5.7. |
| Helm, Grafana and Grafana Loki | Installed the logging stack and inspected Todo logs in 2.10. |
| Prometheus | Queried metrics in 4.3, evaluated a canary in 4.4 and monitored Istio traffic in 5.2. |
| Argo | Used Argo Rollouts for canaries and Argo CD for GitOps in 4.4 and 4.7–4.10. |
| NATS | Delivered Todo events to the Discord broadcaster in 4.6. |
| Istio and Kiali | Configured Ambient and visualized Bookinfo and greeter traffic in 5.2–5.3. |
| NGINX | Served Wikipedia snapshots from a shared volume in 5.4. |
| Knative | Tested autoscaling and revision routing in 5.6 and deployed serverless Ping/Pong in 5.7. |

## Direct use outside the course · blue

- **Application development and identity** — Java, Spring, Quarkus and Keycloak.
- **CI/CD and infrastructure** — Jenkins, GitLab, Terraform and VMware.
- **Cloud providers** — Huawei, AWS and Azure.
- **Databases** — Oracle Database, MariaDB, MySQL, MongoDB, Apache Cassandra, Redis and Microsoft SQL Server.
- **Messaging and RPC** — Apache Kafka, RabbitMQ, Apache ActiveMQ and gRPC.
- **Observability and search** — Elastic, Logstash, Kibana, OpenTelemetry, Nagios, Zabbix and Spring Cloud Sleuth.

## Indirect use in the course · orange

- **containerd** ran containers inside k3s.
- **Flannel** provided pod networking in the local k3s clusters.
- **CoreDNS** resolved internal service names, including the Ping/Pong hostname in 5.7.
- **Envoy** proxied requests for Envoy Gateway and Knative Kourier.

## Screenshot marking guide

The linked captures are the source images. The table gives the marks to draw on them. Entries are listed by product to distinguish them from other products bearing the same vendor's logo.

| Landscape capture | Blue · direct | Orange · indirect |
| --- | --- | --- |
| [Application Definition & Image Build](evidence/application-build.png) | Helm, Quarkus | |
| [Continuous Integration & Delivery](evidence/ci-cd.png) | Argo, GitHub Actions, GitLab, Jenkins | |
| [Database](evidence/database.png) | PostgreSQL, Cassandra, MariaDB, SQL Server, MongoDB, MySQL, Oracle, Redis | |
| [Streaming & Messaging](evidence/messaging.png) | NATS, Kafka, RabbitMQ | |
| [Scheduling & Orchestration](evidence/orchestration.png) | Kubernetes, Knative | |
| [API Gateway, Service Mesh & RPC](evidence/gateway-mesh-rpc.png) | Envoy Gateway, Traefik Proxy, Istio, gRPC | |
| [Service Proxy](evidence/proxy.png) | NGINX | Envoy |
| [Coordination & Service Discovery](evidence/service-discovery.png) | | CoreDNS |
| [Container Runtime](evidence/runtime.png) | | containerd |
| [Cloud Native Network](evidence/network.png) | | Flannel |
| [Security & Compliance](evidence/security.png) | Keycloak | |
| [Automation & Configuration](evidence/automation.png) | Terraform | |
| [Observability](evidence/observability.png) | Prometheus, Grafana, Grafana Loki, Kiali, Elastic, Logstash, OpenTelemetry, Nagios, Zabbix, Spring Cloud Sleuth | |

Use the interactive Landscape to locate k3s, GKE and Docker Hub for the visual submission. Go is documented as direct use in the course. The GoCD tile in the CI/CD capture represents a different project. The outside-course list records general experience with Spring, Java, VMware, Huawei, AWS and Azure as reported. A specific entry such as VMware vSphere or Amazon ECR should be marked only when it matches the product actually used. ActiveMQ and Kibana remain in the written inventory, as the supplied captures do not show standalone entries for them.

## Text for the course form

Blue (direct, course): I wrote Ping/Pong and the DummySite controller in Go. I deployed workloads on Kubernetes with k3s and GKE. I published images to Docker Hub with GitHub Actions, exposed apps with Traefik and Envoy Gateway, and persisted data in PostgreSQL. I installed monitoring with Helm, queried logs with Grafana and Loki, measured metrics with Prometheus, deployed with Argo, and published Todo events with NATS. I used Istio and Kiali for mesh traffic, NGINX to serve Wikipedia, and Knative for serverless Ping/Pong.

Blue (outside the course): Java, Spring, Quarkus, Keycloak, Jenkins, GitLab, Terraform, VMware, Huawei, AWS, Azure, Oracle Database, MariaDB, MySQL, MongoDB, Cassandra, Redis, SQL Server, Kafka, RabbitMQ, ActiveMQ, gRPC, Elastic, Logstash, Kibana, OpenTelemetry, Nagios, Zabbix and Spring Cloud Sleuth.

Orange (indirect): k3s used containerd, Flannel and CoreDNS for container execution, pod networking and DNS. Envoy proxied traffic through Envoy Gateway and Kourier.
