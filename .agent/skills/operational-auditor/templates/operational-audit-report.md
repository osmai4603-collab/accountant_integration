# Operational Audit Report

> **System:** [system name]  
> **Audit ID:** [OA-YYYY-NNN]  
> **Version/revision:** [branch, commit, release, or unknown]  
> **Audit mode:** [Repository / Runtime verification / Focused]  
> **Audit date:** [date]  
> **Environment(s):** [environment or not verified]

## 1. Executive Summary

### Overall conclusion

[State what the evidence supports. Do not declare production readiness from repository-only evidence.]

### Key operational risks

| Priority | Finding | Affected scope | Confidence |
|---|---|---|---|

### Operational maturity

[Overall score or `Not scoreable`, rationale, domain-level summary, and unknown/blocked controls.]

## 2. Scope, Method, and Limitations

### In scope
-

### Out of scope
-

### Method and evidence sources
-

### Limitations and unverified areas
-

### Assumptions
-

## 3. System Operational Profile

Describe only evidence-backed information:

- Services/processes:
- Deployment units and environments:
- Data stores and stateful components:
- Queues, workers, and scheduled jobs:
- Critical external dependencies:
- Operational owners/on-call model:
- Critical user or business operations:

## 4. Operational Journey Assessment

| Journey | Evidence inspected | Status | Runtime-verified? | Gaps |
|---|---|---|---|---|
| Build and release | | | | |
| Deploy and rollback | | | | |
| Startup and shutdown | | | | |
| Observe and diagnose | | | | |
| Incident response | | | | |
| Backup and restore | | | | |
| Migrations and data jobs | | | | |
| Dependency failure and recovery | | | | |

## 5. Domain Scorecard and Coverage

| Domain | Applicability | Controls assessed | Evidence coverage | Maturity | Main gap |
|---|---|---:|---:|---:|---|
| Runtime lifecycle | | | | | |
| Deployment and rollback | | | | | |
| Configuration and environments | | | | | |
| Observability | | | | | |
| Incident response | | | | | |
| Backup and recovery | | | | | |
| Reliability and fault handling | | | | | |
| Data operations and jobs | | | | | |
| Dependencies | | | | | |
| Capacity and scaling | | | | | |
| Maintenance and governance | | | | | |
| Service objectives | | | | | |

Explain scoring formulas, denominators, and exclusions. Use `Insufficient evidence` rather than a misleading percentage.

## 6. Detailed Findings

### OPS-001 — [Finding title]

- **Category / type:**
- **Priority:** P0 / P1 / P2 / P3
- **Impact × likelihood:** [n] × [n] = [score]
- **Confidence:** High / Medium / Low
- **Affected scope:**
- **Status:**

**Observation**  
[What the evidence shows.]

**Evidence**  
[Repository-relative paths and line ranges, sanitized command output, or runtime evidence IDs.]

**Operational scenario and consequence**  
[Trigger → failure mode → impact.]

**Existing/compensating controls**  
[Verified controls or `None evidenced`.]

**Recommendation**  
[Specific, proportionate action.]

**Acceptance criteria**  
[Observable and testable proof that the fix is complete.]

**Suggested owner role / dependencies**  
[Role, or `Owner to be assigned`.]

> Repeat this block for each finding, ordered by priority and risk.

## 7. Operational Metrics

| Metric | Definition/window | Result | Source | Limitations |
|---|---|---:|---|---|

List metrics marked `Not measurable` and what data/instrumentation is needed.

## 8. Backup, Recovery, and Continuity

Document backup scope, evidence of integrity checks, restore testing, stated/measured RPO and RTO, and limitations. Explicitly distinguish scheduled backups from proven restoration.

## 9. Observability and Incident Readiness

Assess critical signals, alert actionability, ownership, runbooks, escalation, incident records, and post-incident improvement.

## 10. Coverage and Evidence Register

### Coverage matrix

| Domain/control | Status | Evidence IDs | Reason / limitation |
|---|---|---|---|

### Evidence register

| Evidence ID | Source | Claim supported | Scope/date | Caveat |
|---|---|---|---|---|

## 11. Remediation Roadmap

| Horizon | Recommendation | Related findings | Dependency | Owner role | Completion evidence |
|---|---|---|---|---|---|
| Immediate | | | | | |
| Short term | | | | | |
| Medium term | | | | | |
| Continuous improvement | | | | | |

## 12. Final Assessment

State:

- What is demonstrably operationally effective.
- The highest risks to deployment, service continuity, diagnosis, and recovery.
- What was not verified and why.
- Whether the evidence is sufficient to make an operational-readiness conclusion.

Do not issue a blanket `production-ready` statement unless the audit scope and evidence genuinely support it, including runtime and recovery validation appropriate to system criticality.
