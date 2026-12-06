# Production Readiness Audit Checklist

Use stable Control IDs in every assessment. Assign each item a status: `VERIFIED`, `PARTIALLY VERIFIED`, `NOT VERIFIED`, `FAILED`, or `NOT APPLICABLE`. Record evidence IDs, component IDs, date/context, criticality, and release-gate flag. `NOT VERIFIED` is not a pass. If a control is not applicable, record the reason. This checklist is a control catalog starter; tailor it to the actual system and do not force irrelevant controls.

## Scope, system map, and ownership

- [ ] `SCP-001` Release candidate, artifact/commit, and target environment identified.
- [ ] `SCP-002` Deployment and operating model understood.
- [ ] `SCP-003` Critical capabilities and user/business journeys identified.
- [ ] `SCP-004` Data sensitivity, criticality, operating expectations, and obligations identified.
- [ ] `SCP-005` Product, technical, security, and operational owners identified where applicable.
- [ ] `SCP-006` Scope boundaries, exclusions, assumptions, and access limitations recorded.
- [ ] `SCP-007` System-component inventory and coverage matrix created.

## Software engineering and testing

- [ ] `SWE-001` Build is reproducible and dependencies are controlled.
- [ ] `SWE-002` Runtime and platform versions are supported.
- [ ] `SWE-003` Configuration is separated, validated, and safely managed.
- [ ] `SWE-004` Error handling, resource lifecycle, concurrency, and graceful shutdown reviewed where relevant.
- [ ] `SWE-005` Critical code paths and high-risk technical debt reviewed.
- [ ] `TST-001` Critical requirements map to identifiable test cases.
- [ ] `TST-002` Relevant unit, integration, contract, end-to-end, negative, and regression tests passed against the candidate where applicable.
- [ ] `TST-003` Skipped, flaky, disabled, and ignored tests reviewed.
- [ ] `TST-004` Acceptance evidence exists for critical capabilities.
- [ ] `TST-005` Test environment parity and test data quality are adequate.

## CI/CD, artifacts, and release

- [ ] `CICD-001` Candidate artifact is traceable to tested source and build run.
- [ ] `CICD-002` Artifact and dependency integrity/provenance controls reviewed.
- [ ] `CICD-003` Pipeline secrets, identities, permissions, and approvals are protected.
- [ ] `CICD-004` Environment promotion and release audit trail are controlled.
- [ ] `REL-001` Deployment is repeatable and rehearsed in a suitable environment.
- [ ] `REL-002` Health checks and post-deployment smoke tests are defined and verified.
- [ ] `REL-003` Rollback, roll-forward, or containment is feasible and tested as applicable.
- [ ] `REL-004` Migration compatibility, ordering, and recovery are addressed.
- [ ] `REL-005` Release scope, approvals, known issues, and decision authority are explicit.

## Infrastructure and security

- [ ] `INF-001` Environment separation and configuration reviewed.
- [ ] `INF-002` Capacity, quotas, storage, networking, DNS, certificates, and TLS checked where applicable.
- [ ] `INF-003` Availability design and failure domains understood from evidence.
- [ ] `INF-004` Infrastructure configuration drift and reproducibility addressed.
- [ ] `SEC-001` Authentication and authorization are enforced and tested.
- [ ] `SEC-002` Least privilege, service identities, and privileged access reviewed.
- [ ] `SEC-003` Secrets are protected; access, rotation, and revocation are defined.
- [ ] `SEC-004` Encryption and sensitive-data handling reviewed.
- [ ] `SEC-005` Vulnerability findings, dependency risks, and remediation reviewed.
- [ ] `SEC-006` Audit logging and security incident procedures exist where required.

## Data, backup, and recovery

- [ ] `DAT-001` Data integrity constraints, transactions, idempotency, and consistency reviewed.
- [ ] `DAT-002` Migration and reconciliation plan tested in a suitable environment.
- [ ] `DAT-003` Retention, archival, deletion, privacy, and export requirements addressed.
- [ ] `REC-001` Backup scope, frequency, retention, encryption, access, and isolation verified.
- [ ] `REC-002` Restore exercise completed and recorded with integrity verification.
- [ ] `REC-003` RPO/RTO defined where required and supported by evidence.
- [ ] `REC-004` Disaster recovery dependencies, runbook, and recovery sequence reviewed.
- [ ] `REC-005` Partial migration/restore failure and recovery paths addressed.

## Reliability, observability, performance, and dependencies

- [ ] `RELIA-001` Timeouts, retries, backoff, idempotency, and overload behavior reviewed.
- [ ] `RELIA-002` Queue/job failures, replay, dead-letter, and backpressure paths addressed where relevant.
- [ ] `RELIA-003` Dependency failures, graceful degradation, and recovery behavior reviewed.
- [ ] `OBS-001` Critical service indicators, logs, dashboards, and traces exist where relevant.
- [ ] `OBS-002` Alerts are actionable, routed, owned, and tested.
- [ ] `OBS-003` Logs and telemetry are searchable, retained, and protected from secret/PII leakage.
- [ ] `PERF-001` Performance/load evidence matches expected workload assumptions.
- [ ] `PERF-002` Capacity limits, resource headroom, and scaling behavior are understood.
- [ ] `DEP-001` Critical runtime, data, build-time, vendor, and operational dependencies identified.
- [ ] `DEP-002` Single points of failure, shared failure domains, fallbacks, and blast radius assessed.

## Quality attributes, operations, governance, and cost

- [ ] `QA-001` Stakeholder quality goals and applicable quality attributes are identified.
- [ ] `QA-002` Quality scenarios, targets, measurement methods, and evidence are recorded; unspecified targets are explicit.
- [ ] `OPS-001` Service ownership, escalation, and support coverage are explicit.
- [ ] `OPS-002` Runbooks are current, actionable, accessible, and exercised where needed.
- [ ] `OPS-003` Incident response, maintenance, patching, credential, and certificate renewal are covered.
- [ ] `GOV-001` Applicable compliance/privacy obligations and specialist confirmation needs identified.
- [ ] `GOV-002` Accepted risks have accountable authority, mitigation, expiry/review, and rollback trigger.
- [ ] `COST-001` Production cost assumptions, resource visibility, quotas, and cost anomaly ownership reviewed where applicable.

## Metrics, evidence, remediation, and verdict integrity

- [ ] `MET-001` Counts by status, denominators, N/A exclusions, and verification/evidence-coverage rates reported.
- [ ] `MET-002` Critical Gate Verification Rate reported; metrics do not override gate rules.
- [ ] `EVD-001` Evidence Registry records provenance, integrity, relevance, freshness, directness, and sanitization.
- [ ] `EVD-002` Findings, controls, components, evidence, and remediation are traceably linked.
- [ ] `RISK-001` Severity, likelihood/unknown, confidence, inherent risk, and residual risk consistently recorded.
- [ ] `REM-001` Remediation items use lifecycle states and objective verification criteria.
- [ ] `REP-001` Assessment fingerprint and reproduction details recorded for executed checks.
- [ ] `REP-002` Report Quality Gate completed; exceptions are explicit.
- [ ] `VER-001` Critical gates assessed before any overall verdict.
- [ ] `VER-002` Not verified controls are not counted as passes.
- [ ] `VER-003` Evidence applies to the exact release candidate and target, or limitation is explicit.
- [ ] `VER-004` Repository review is not represented as live operational verification.
- [ ] `VER-005` GO / CONDITIONAL GO / NO-GO rationale is explicit and traceable to evidence and findings.
