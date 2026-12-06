# Technical Inspection Protocol

## 1. Purpose

Turn each readiness domain into a repeatable inspection without assuming a specific language, framework, cloud, database, or repository layout. Adapt the protocol to the actual system and document skipped checks.

## 2. Inspection sequence

For each component/control:

1. **Locate:** identify authoritative files, manifests, tests, pipeline definitions, IaC, dashboards, reports, and owners.
2. **Understand:** read surrounding context and trace configuration to its consumers. Do not judge isolated snippets without checking how they are invoked.
3. **Validate:** use the least-invasive check that can establish the claim: static inspection, existing test result, safe local test, staging evidence, or authorized read-only environment inspection.
4. **Correlate:** compare source configuration with runtime/deployment evidence and the exact release candidate.
5. **Record:** create Evidence Registry entries and update component/control coverage.
6. **Conclude:** assign status, confidence, limitation, and release implication.

## 3. Domain inspection prompts

| Domain | Locate and inspect | Useful validation | Common false positive to avoid |
| --- | --- | --- | --- |
| Build and dependencies | manifests, lockfiles, build scripts, runtime versions, artifact metadata | clean reproducible build; dependency/license/security reports | lockfile exists, therefore build is reproducible |
| Tests | test inventory, CI jobs, test data, reports, skipped/xfail settings | run authorized tests against candidate; map requirements to test IDs | test files exist, therefore tests passed |
| CI/CD | workflow definitions, runners, permissions, secrets references, approvals, artifact promotion | inspect effective permissions and a successful candidate run | pipeline YAML exists, therefore release path is protected |
| Deployment | deployment manifests/scripts, configuration, migration order, health checks, rollback steps | non-production rehearsal, smoke tests, rollback/containment exercise | documented rollback, therefore rollback is feasible |
| Infrastructure | IaC, network/storage/compute definitions, quotas, TLS/DNS, environment separation | plan/diff review; read-only environment inspection | IaC exists, therefore live environment matches it |
| Security | identity policies, authorization checks, secret references, dependency reports, audit events | authorized static/security scans and negative access tests | authentication exists, therefore authorization is correct |
| Data | schema, migrations, constraints, transactions, retention, backup policies | migration rehearsal, reconciliation, restore and integrity checks | migration script exists, therefore migration is safe |
| Recovery | backup configuration, storage separation, restore runbooks, DR dependencies | restore drill with measured RPO/RTO and integrity verification | backup job succeeded, therefore restore works |
| Reliability | timeouts, retry policies, queues, limits, dependency handling, graceful shutdown | fault/chaos tests in authorized non-production scope | retry logic exists, therefore overload is controlled |
| Observability | logs, metrics, traces, dashboards, alert rules, routing, runbooks | alert test and operator response walkthrough | agent/library installed, therefore failures are detectable |
| Performance | workload model, load reports, resource metrics, quotas, DB/queue capacity | controlled load, stress, spike, and soak testing as appropriate | one benchmark predicts production capacity |
| Operations | ownership, escalation, support coverage, runbooks, maintenance and access processes | tabletop or operational rehearsal | runbook exists, therefore responders can execute it |
| Governance/privacy/cost | obligations, approvals, data lifecycle, vendor terms, budgets and owners | authoritative approval/contract/configuration evidence | policy statement exists, therefore obligation is met |

## 4. Execution safety tiers

Classify a proposed check before running it:

- **Tier 0 — Read-only inspection:** read files, list metadata, inspect reports, query documented read-only interfaces. Default allowed within workspace permissions.
- **Tier 1 — Local reversible validation:** parse/lint, static analysis, or tests in an isolated local environment. Inspect the command and its scripts first; use only when dependencies and side effects are understood.
- **Tier 2 — Non-production stateful validation:** integration tests, migrations, deployment rehearsals, restore exercises, load/fault tests. Requires explicit authorization and a controlled target.
- **Tier 3 — Production mutation or disruptive test:** deployment, migration, failover, deletion, credential rotation, load/fault injection, or other production changes. Do not perform under this skill without separate explicit authorization, approved change controls, and a safe execution plan. Destructive production actions remain prohibited unless separately and specifically authorized and safely governed.

Before any command, inspect its exact invocation and likely side effects. Do not run unknown package scripts, install hooks, migration commands, cleanup commands, or scripts that can access production simply because they appear in a manifest. Do not expose secrets in terminal output or reports.

## 5. Command and result recording

For executed checks, record:

- exact command or job identifier, with secrets and sensitive arguments redacted;
- working directory and relevant configuration;
- tool/runtime versions;
- start/end timestamp and exit status;
- target commit/artifact and environment;
- concise output summary and full sanitized output location when available;
- whether execution was complete, partial, skipped, or interrupted;
- known environmental constraints.

A command's exit code is not sufficient when the command can mask failures or when output indicates partial execution. Inspect the output and the test/report summary.

## 6. Missing capability handling

If tools, permissions, connectivity, target environments, or vendor evidence are unavailable:

1. do not simulate or imply the check was performed;
2. record the exact unavailable capability and affected controls/components;
3. mark the controls `NOT VERIFIED` or `PARTIALLY VERIFIED` as appropriate;
4. state the evidence required and the responsible owner role;
5. identify whether the gap blocks release under the critical gate rules.

## 7. Finding standard

A finding should include: observed condition, evidence IDs, expected control/requirement, impact and plausible failure scenario, affected components, severity, confidence, release implication, recommended correction, and objective verification criteria. Separate verified facts from causal hypotheses.
