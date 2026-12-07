# Kubernetes Deployment Reference (`deploy/k8s/`)

Standard Kubernetes manifests for running `accountant-integration` across its three isolated runtime planes:

- **Data Plane** ([api-deployment.yaml](api-deployment.yaml)): `accountant-integration-api` (`:8080`, `/v1/inbound/...`, `/livez`, `/readyz`, `/startupz`).
- **Worker Plane** ([worker-deployment.yaml](worker-deployment.yaml)): `accountant-integration-worker` (health, Prometheus `/metrics`, and the authenticated internal engine-status endpoint on `WORKER_HEALTH_ADDR=:8081`).
- **Control Plane** ([admin-deployment.yaml](admin-deployment.yaml)): `accountant-integration-admin` (`:8080`, `/admin/v1/...`, `/livez`, `/readyz`, `/startupz`). Kept off the public [ingress.yaml](ingress.yaml). It reaches engine status only through the worker's internal endpoint and never receives `ENGINE_DB_DSN`.

## Security & Configuration Separation

- Non-sensitive settings live in [configmap.yaml](configmap.yaml).
- Sensitive credentials live in [secret.example.yaml](secret.example.yaml) as **placeholders only**. Provision real `Secret` objects via External Secrets Operator, Sealed Secrets, or `kubectl create secret` before deploying.
- Connector signing and OAuth secrets (`secret_ref` values registered via Admin API) are resolved by `EnvSecretRefResolver` from environment variables named `CONNECTOR_SECRET_REF_<NORMALIZED_REF>` (uppercase, with `.`, `:`, `/`, `-` replaced by `_`; e.g., `vault/pos` -> `CONNECTOR_SECRET_REF_VAULT_POS`). Both `api` and `worker` mount `accountant-integration-connector-secrets` (`optional: true`) via `envFrom`. When using External Secrets Operator, sync your secret manager entries into `accountant-integration-connector-secrets`.
- All pods enforce `runAsNonRoot: true`, `runAsUser: 65532`, `runAsGroup: 65532`, `allowPrivilegeEscalation: false`, `readOnlyRootFilesystem: true`, and `capabilities.drop: ["ALL"]` matching the `restricted` Pod Security Standard in [namespace.yaml](namespace.yaml).

## Distributed Rate Limiting at Ingress / API Gateway

The in-process rate limiter (`HTTP_RATE_LIMIT_RPS`, `HTTP_RATE_LIMIT_BURST`) in `cmd/api` and `cmd/admin` is **per-replica** in-memory state. When running multiple `api` replicas behind a load balancer:

1. Enforce global/distributed rate limiting at the Ingress or API Gateway (see `nginx.ingress.kubernetes.io/limit-rps` and `limit-burst-multiplier` in [ingress.yaml](ingress.yaml), or equivalent Envoy/Kong/Cloud Armor policies).
2. Configure `HTTP_TRUSTED_PROXY_CIDRS` in [configmap.yaml](configmap.yaml) to match your Ingress/LB subnet CIDRs so the per-pod fallback limiter extracts the real client IP from `X-Forwarded-For` instead of throttling the Ingress IP.
3. Keep `HTTP_RATE_LIMIT_RPS` / `HTTP_RATE_LIMIT_BURST` enabled as a per-pod safety backstop against single-pod overload.
