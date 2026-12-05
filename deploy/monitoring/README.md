# Monitoring & Alerting (`deploy/monitoring/`)

This directory contains Prometheus alerting rules ([alerts.yaml](alerts.yaml)) and a Grafana dashboard definition ([dashboard.json](dashboard.json)) built strictly from the metrics exported by [metrics.go](../../internal/observability/metrics.go) on the worker `GET /metrics` endpoint ([main.go](../../cmd/worker/main.go)).

## Exported Metric Inventory

| Metric Name | Type | Labels | Source |
| :--- | :--- | :--- | :--- |
| `accountant_integration_events_received_per_second` | `gauge` | — | `inbox_events` 5m average rate |
| `accountant_integration_processing_duration_seconds` | `gauge` | — | `event_processing_attempts` 5m average duration |
| `accountant_integration_inbox_depth` | `gauge` | `status` | `inbox_events` grouped by `status` |
| `accountant_integration_outbox_depth` | `gauge` | `status` | `outbox_messages` grouped by `status` |
| `accountant_integration_dead_letter_depth` | `gauge` | — | Total rows in `dead_letter_events` |
| `accountant_integration_reconciliation_runs` | `gauge` | `status` | `reconciliation_runs` grouped by `status` |
| `accountant_integration_reconciliation_items` | `gauge` | `status` | `reconciliation_items` grouped by `status` |
| `accountant_integration_circuit_breaker_state` | `gauge` | `state` (`closed`, `open`, `half_open`) | Worker replica circuit breaker state |
| `accountant_integration_retry_budget_used` | `gauge` | — | Process-local retry budget used |
| `accountant_integration_retry_budget_limit` | `gauge` | — | Process-local retry budget limit |

> **Note on HTTP `429` / Rate Limiting:** `internal/observability/metrics.go` does not export a dedicated HTTP `429` counter. Rate-limit and downstream throttling pressure is monitored via `accountant_integration_events_received_per_second`, `accountant_integration_retry_budget_used` / `accountant_integration_retry_budget_limit`, `accountant_integration_inbox_depth{status="RETRY_WAIT"}`, and `accountant_integration_outbox_depth{status="RETRY_WAIT"}`, alongside ingress/gateway HTTP metrics.
