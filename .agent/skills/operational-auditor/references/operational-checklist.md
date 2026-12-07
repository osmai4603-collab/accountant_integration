# Operational Domain Checklist

Use this as a coverage framework, not a mechanical pass/fail list. Adapt controls to the system's actual deployment model and business criticality.

## A. Service lifecycle and runtime behavior

- [ ] Process entry points and runtime commands are identifiable and consistent with deployment definitions.
- [ ] Startup validates essential configuration and handles dependency unavailability predictably.
- [ ] Readiness and liveness checks have distinct, appropriate meanings where needed.
- [ ] Health checks do not report ready before critical initialization is complete.
- [ ] Graceful shutdown stops accepting work, drains in-flight work where feasible, and closes resources.
- [ ] Process supervision, restart behavior, and termination timeouts are configured appropriately.
- [ ] Runtime resource limits and file/connection limits are considered.
- [ ] Multiple instances do not rely on unsafe local state unless that is intentional and documented.
- [ ] Crash loops and repeated restarts are visible to operators.

## B. Build, release, deployment, and rollback

- [ ] Build and release steps are repeatable and versioned.
- [ ] Build artifacts are identifiable and promoted consistently between environments.
- [ ] Deployment is automated or has a documented, repeatable manual procedure.
- [ ] Environment-specific settings are externalized from immutable artifacts.
- [ ] Deployment approvals and production change controls match system criticality.
- [ ] Rollout strategy is appropriate (rolling, blue/green, canary, maintenance window, or justified alternative).
- [ ] Health gates prevent traffic shifting to an unhealthy release.
- [ ] Rollback or roll-forward is documented and technically feasible.
- [ ] Rollback accounts for database schema, data format, and message compatibility.
- [ ] Post-deployment smoke checks and ownership are defined.
- [ ] Failed or partial deployment behavior is understood.
- [ ] Release provenance and deployed revision can be identified.

## C. Environment and runtime configuration

- [ ] Required configuration keys, defaults, and validation are documented.
- [ ] Missing or malformed configuration fails clearly rather than silently disabling critical behavior.
- [ ] Development, test, staging, and production differences are explicit and controlled.
- [ ] Configuration changes are traceable and have a safe rollout path.
- [ ] Secrets are injected through an appropriate secret mechanism and are not logged or committed.
- [ ] Secret, certificate, and credential rotation has an operational process.
- [ ] Feature flags have owners, safe defaults, and cleanup/expiry expectations.
- [ ] Configuration drift between instances/environments can be detected.

## D. Observability and diagnostics

- [ ] Logs are structured or consistently parseable and include useful correlation identifiers.
- [ ] Logs expose operational state without leaking secrets or sensitive data.
- [ ] Log levels and retention are appropriate for support and cost.
- [ ] Key service, dependency, queue, and business-operation metrics are available.
- [ ] Distributed tracing or equivalent request/job correlation exists where multi-hop diagnosis requires it.
- [ ] Dashboards answer service health, traffic, error, latency, saturation, and dependency questions.
- [ ] Alerts are actionable, owned, severity-calibrated, and linked to runbooks.
- [ ] Alert thresholds and notification paths are tested or supported by incident evidence.
- [ ] Telemetry failure does not silently remove all failure visibility.
- [ ] Operators can identify the deployed version and relevant environment from telemetry.

## E. Incident response and support

- [ ] Service ownership and escalation path are documented.
- [ ] Incident severity levels and response expectations are defined where appropriate.
- [ ] Runbooks cover common failure modes and high-risk operational actions.
- [ ] Runbooks identify prerequisites, decision points, rollback steps, verification, and escalation.
- [ ] Incident communication and status update responsibilities are clear.
- [ ] Incident records capture timeline, impact, cause, mitigation, and follow-up actions.
- [ ] Post-incident reviews result in tracked corrective actions.
- [ ] Operational access is sufficient for responders but not unnecessarily broad.
- [ ] Support can distinguish application failures from infrastructure and external dependency failures.

## F. Backup, restore, and disaster recovery

- [ ] Critical data and state are classified for backup and recovery needs.
- [ ] Backup scope, frequency, retention, encryption, and ownership are defined.
- [ ] Backup jobs report success/failure and alert on missed or invalid backups.
- [ ] Backup integrity is checked; existence alone is not treated as recoverability.
- [ ] Restore procedures are documented and tested in an isolated or safe environment.
- [ ] Restored data is validated for completeness and application usability.
- [ ] RPO and RTO are explicitly defined from business requirements or marked unknown.
- [ ] Measured recovery results are compared with stated RPO/RTO.
- [ ] Disaster recovery dependencies, credentials, infrastructure, and sequence are documented.
- [ ] Backup retention and deletion behavior are understood and protected from accidental loss.
- [ ] Recovery includes queues, object storage, configuration, secrets, and other stateful dependencies where relevant.

## G. Reliability and fault handling

- [ ] Network and dependency calls have appropriate timeouts.
- [ ] Retries are bounded and use suitable backoff/jitter where applicable.
- [ ] Retry behavior is safe for non-idempotent operations or protected by idempotency controls.
- [ ] Circuit breaking, bulkheads, rate limits, or load shedding are used where justified by failure modes.
- [ ] Partial dependency failure is handled explicitly.
- [ ] Failure responses do not create uncontrolled retry storms.
- [ ] Resource exhaustion and connection-pool limits are considered.
- [ ] Degraded-mode behavior and recovery are defined for critical dependencies.
- [ ] Data consistency and duplicate processing risks are addressed in failure/retry flows.
- [ ] Fault injection or resilience tests exist where justified; destructive production testing is not assumed.

## H. Data operations, queues, and scheduled work

- [ ] Database migrations are versioned, repeatable, observable, and safely ordered.
- [ ] Migration duration, locking, and compatibility risks are considered.
- [ ] Long-running data changes have progress, restart, and reconciliation strategies.
- [ ] Scheduled jobs have ownership, schedule definitions, time-zone handling, and overlap policy.
- [ ] Jobs are idempotent or otherwise protected from duplicate execution.
- [ ] Queue consumers have bounded retries and dead-letter or equivalent handling.
- [ ] Operators can inspect, replay, reconcile, or safely discard failed work with controls.
- [ ] Queue depth, age, processing rate, and failure rates are observable where relevant.
- [ ] Data retention, archival, purge, and restore operations are documented and safe.
- [ ] Backfills and reprocessing have capacity and customer-impact safeguards.

## I. External and internal dependencies

- [ ] Critical dependencies and their operational owners are inventoried.
- [ ] Dependency timeouts, retry behavior, and failure modes are documented/configured.
- [ ] Provider quotas, rate limits, maintenance windows, and support channels are considered.
- [ ] Dependency credentials and endpoint changes have safe rotation procedures.
- [ ] Degraded operation is understood when a dependency is unavailable.
- [ ] Integration failures are observable and can be reconciled after recovery.
- [ ] Dependency health checks do not make service readiness misleading or cause cascading failure.

## J. Capacity, performance operations, and scaling

- [ ] Expected workload and critical traffic patterns are documented or explicitly unknown.
- [ ] CPU, memory, storage, connections, queue capacity, and downstream quotas are monitored.
- [ ] Resource requests/limits and scaling bounds are appropriate to deployment model.
- [ ] Autoscaling signals and stabilization behavior are appropriate where used.
- [ ] Capacity headroom and saturation thresholds are defined for critical components.
- [ ] Load-test or capacity-test evidence is available for systems where demand warrants it.
- [ ] Disk growth, log volume, database growth, and retention effects are considered.
- [ ] Cost spikes and runaway resource consumption are visible to operators.

## K. Maintenance and operational governance

- [ ] Runtime, platform, database, and dependency upgrade responsibilities are assigned.
- [ ] Patch and upgrade cadence is defined for operationally critical components.
- [ ] Certificates, keys, tokens, domains, and licenses have renewal/expiry ownership.
- [ ] Scheduled maintenance and breaking changes have communication procedures.
- [ ] Operational procedures are version-controlled and reviewed.
- [ ] Configuration and infrastructure changes are traceable.
- [ ] Obsolete jobs, services, alerts, dashboards, and feature flags are periodically reviewed.
- [ ] Operational toil and recurring manual intervention are tracked.

## L. Operational service objectives

- [ ] Service-level indicators (SLIs) reflect user-visible reliability where appropriate.
- [ ] SLO targets are defined from business needs, not guessed during the audit.
- [ ] Error-budget or equivalent reliability decision process exists where useful.
- [ ] SLA commitments are distinguished from internal SLOs.
- [ ] Service objectives have measurement windows, data sources, owners, and review cadence.
- [ ] Known gaps between observed performance and objectives trigger tracked actions.

## Final coverage status

For each domain, report one of: `Assessed`, `Partially assessed`, `Not assessed`, `Blocked`, or `Not applicable`. For individual controls use the status set defined in `SKILL.md`. Include a reason for every `Not assessed`, `Blocked`, or `Not applicable` domain.
