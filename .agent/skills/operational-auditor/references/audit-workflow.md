# Operational Audit Workflow — Detailed Procedure

## 1. Audit framing

Create an audit record containing:

| Field | Required value |
|---|---|
| Audit ID | Unique identifier, e.g. `OA-2026-001` |
| System/repository | Exact name and root |
| Revision | Branch, commit, release, or `not available` |
| Audit mode | Repository, runtime verification, or focused |
| Scope | Services and domains included |
| Environment | Development/test/staging/production, or unknown |
| Criticality | Source-backed classification, or unknown |
| Evidence window | Dates/times covered by supplied telemetry or records |
| Limitations | Missing access, unavailable logs, unavailable runtime, etc. |

Do not delay a repository audit because some framing fields are unknown. Mark them unknown and continue.

## 2. Inventory before judgement

Build a list of services, workers, databases, queues, scheduled tasks, external integrations, deployment units, environments, and operational owners. Trace references from deployment configuration to actual commands and service entry points. Search for duplicate or stale deployment definitions and note contradictions.

Suggested repository discovery areas (adapt to the stack):

- `Dockerfile*`, `compose*.yml`, `docker-compose*.yml`
- `.github/workflows/`, `.gitlab-ci.yml`, `Jenkinsfile`, pipeline definitions
- `k8s/`, `helm/`, `charts/`, `terraform/`, `infra/`, platform manifests
- `scripts/`, `deploy/`, `release/`, `migrations/`
- `.env.example`, config templates, settings modules
- `docs/`, `runbooks/`, `operations/`, `alerts/`, dashboards
- health/readiness/liveness endpoints and startup/shutdown handlers

These names are search hints, not mandatory directory conventions.

## 3. Domain assessment

For each checklist item, record:

- Applicability and reason.
- Evidence reviewed.
- Status: Verified / Implemented, unverified / Partially implemented / Missing / Unknown / Not applicable / Blocked.
- Operational implication.
- Whether it becomes a finding or simply a coverage limitation.

Use `Missing` only when the inspected scope is sufficient to support absence. Use `Unknown` when evidence is incomplete.

## 4. Operational journey tracing

Trace the sequence, not just the artifacts. Example for deployments:

1. Identify the trigger and approval rules.
2. Identify build inputs and reproducibility controls.
3. Identify artifact versioning and provenance.
4. Identify environment-specific configuration injection.
5. Identify rollout strategy and health gates.
6. Identify schema/data migration ordering.
7. Identify rollback or roll-forward path.
8. Identify post-deploy verification and ownership.

Repeat equivalent tracing for incident detection, recovery, data restoration, background jobs, and dependency failures.

## 5. Evidence triangulation

Where possible compare at least two evidence types, such as configuration plus runbook, or alert rule plus incident record. A configuration file proves intent/configuration, not operational success. A runbook proves documentation, not that an operator can execute it. A successful test proves only the tested path, version, and environment.

## 6. Coverage accounting

Coverage must be explicit. Report:

- Domains assessed.
- Domains partially assessed.
- Domains not assessed and why.
- Controls blocked by missing access or unavailable evidence.
- Runtime paths not exercised.

Do not compute a success percentage by silently excluding unknown or blocked controls. If presenting a completion ratio, show its denominator and separate applicability, assessment coverage, and control effectiveness.

## 7. Cross-domain reasoning

Check operational dependencies between controls. Examples:

- Alerts are not useful without ownership and actionable runbooks.
- A backup schedule does not establish recoverability without restore testing.
- A rollback may be unsafe when database migrations are destructive or backward-incompatible.
- Retries may amplify an outage when backoff, jitter, and idempotency are missing.
- Autoscaling may not help when database connections or downstream quotas are the bottleneck.
- Health checks may create false confidence if they do not represent readiness for real traffic.
- A successful deployment may still be operationally unsafe without observability and a clear rollback decision.

## 8. Finding validation

Before reporting a finding:

1. Confirm the evidence belongs to the audited revision/scope.
2. Search for compensating controls or alternate implementation paths.
3. Determine whether it is a root cause, symptom, or evidence gap.
4. Identify the affected service, environment, data, and operational journey.
5. Assign impact, likelihood, priority, and confidence separately.
6. Define a testable acceptance criterion.

## 9. Remediation roadmap

Group actions by urgency and dependencies:

- Immediate containment: reduce exposure to an active high-impact operational failure.
- Foundational controls: establish minimum deployment, monitoring, backup, and ownership capabilities.
- Reliability improvements: strengthen resilience, recovery, and capacity handling.
- Optimization: automate toil, improve service objectives, and reduce unnecessary operational cost.

For each action identify an owner role (not an invented person), dependencies, and measurable completion evidence. If ownership is unknown, say `Owner to be assigned`.
