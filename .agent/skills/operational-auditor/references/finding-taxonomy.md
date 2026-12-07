# Operational Finding Taxonomy

Use one primary category per finding and optional secondary tags.

| Category | Meaning | Typical examples |
|---|---|---|
| `DEPLOYMENT` | Build, release, rollout, rollback, or change execution weakness | No reliable rollback path; deployment bypasses health gates. |
| `RUNTIME` | Process lifecycle, readiness, shutdown, or runtime configuration weakness | App accepts traffic before initialization; abrupt termination loses work. |
| `OBSERVABILITY` | Insufficient logs, metrics, traces, dashboards, or alerting | Critical job failures are not surfaced to operators. |
| `INCIDENT_RESPONSE` | Ownership, escalation, runbook, or incident-learning weakness | High-impact incident has no actionable response procedure. |
| `BACKUP_RECOVERY` | Backup integrity, restore, RTO/RPO, or DR weakness | Backups exist but no restore validation is evidenced. |
| `RELIABILITY` | Fault handling, retries, resilience, or graceful degradation weakness | Unbounded retries amplify dependency outage. |
| `DATA_OPERATIONS` | Migrations, queues, scheduled jobs, retention, or reconciliation weakness | Job has no duplicate-execution protection or failure recovery. |
| `CAPACITY` | Resource, scaling, saturation, or capacity-planning weakness | No visibility into database connection saturation. |
| `DEPENDENCY_OPERATIONS` | Third-party or internal dependency operation and recovery weakness | Provider outage cannot be detected or reconciled. |
| `MAINTENANCE` | Upgrades, certificates, lifecycle, toil, or operational governance weakness | No owner/process for expiring certificates. |
| `SERVICE_OBJECTIVES` | SLI, SLO, SLA, or reliability review weakness | Critical service has no defined user-visible reliability objective. |

## Finding types

- **Control failure:** an operational control is absent or ineffective.
- **Control weakness:** a control exists but has a material limitation.
- **Verification gap:** a control is claimed/configured but effectiveness is not evidenced.
- **Documentation gap:** the operational mechanism may exist, but operators lack necessary instructions. Do not automatically equate this with absence of the mechanism.
- **Ownership gap:** no clear accountable role for a critical operational activity.
- **Operational inconsistency:** different files, environments, services, or procedures contradict one another.

## Deduplication

Group symptoms under one root cause when the same control gap drives them. Keep separate findings when remediation owners, failure modes, or acceptance criteria materially differ. Link related finding IDs rather than copying the same evidence and recommendation.

## ID convention

Use `OPS-001`, `OPS-002`, and so on, stable within one report. Evidence IDs use `EV-001`; recommendations use `REC-001` where useful.

## Minimum finding structure

- ID and concise title.
- Category and finding type.
- Affected service/environment/process.
- Status and evidence references.
- Observation and operational failure scenario.
- Impact, likelihood, score, priority, and confidence.
- Existing/compensating controls.
- Recommendation and owner role.
- Acceptance criteria and safe validation method.
