# Production Readiness Assessment Report

> Assessment date/time: YYYY-MM-DD hh:mm TZ  
> System / product: `<name>`  
> Release candidate: `<version / commit / artifact / build>`  
> Production target: `<environment / deployment model>`  
> Active role: Full Production Readiness Auditor  
> Assessment mode: Repository / Environment / Evidence / Release rehearsal  
> Methodology revision: `<revision>`

## 1. Executive Production Readiness Decision

- Verdict: GO / CONDITIONAL GO / NO-GO
- Critical blockers:
- High risks:
- Key reasons:
- Release restrictions / rollout conditions:
- Decision authority / approvals evidenced:

## 2. System and Production Context

- Purpose and critical capabilities:
- Critical user/business journeys:
- Deployment and operating model:
- Runtime components and environments:
- Data sensitivity and critical dependencies:
- Operating expectations / service objectives:
- Scope boundaries, assumptions, and exclusions:

## 3. Assessment Fingerprint and Evidence Quality

- Repository / branch / commit:
- Candidate artifact / build ID:
- Environment/configuration revision:
- Assessment start/end and time zone:
- Tools and versions:
- Checks / procedures performed:
- Evidence limitations and sanitization:

| Evidence ID | Source and exact locator | Date | Candidate / environment | Scope and what it proves | Quality | Limitation |
|---|---|---|---|---|---|---|

## 4. System-Component Coverage Matrix

| Component ID | Component / type | Location | Criticality | Inspection scope | Control IDs | Evidence IDs | Coverage state | Limitation |
|---|---|---|---|---|---|---|---|---|

Coverage summary: total identified / inspected / partially inspected / not inspected / out of scope. Explicitly list critical/high components not fully inspected.

## 5. Readiness Metrics Dashboard

Assessment denominator: `<A applicable controls>`; N/A excluded: `<count>`.

| Measure | Numerator | Denominator | Result | Interpretation / limitation |
| --- | ---: | ---: | ---: | --- |
| VERIFIED rate | | | | |
| PARTIALLY VERIFIED rate | | | | |
| NOT VERIFIED rate | | | | |
| FAILED rate | | | | |
| Evidence coverage rate | | | | |
| Critical gate verification rate | | | | |
| Optional weighted conformance index | | | | Descriptive only; never overrides gates |

| Domain | Applicable controls | Verified | Partial | Not verified | Failed | Critical/high gaps | Domain conclusion |
|---|---:|---:|---:|---:|---:|---|---|

## 6. Domain and Quality Attribute Assessments

For each applicable domain: scope, control IDs, findings, evidence IDs/quality, status, limitations, and release implication.

### 6.1 Software Engineering

### 6.2 Testing and Verification

### 6.3 CI/CD and Artifact Integrity

### 6.4 Deployment and Release

### 6.5 Infrastructure and Environments

### 6.6 Security

### 6.7 Data Integrity and Migrations

### 6.8 Backup and Disaster Recovery

### 6.9 Reliability and Resilience

### 6.10 Observability and Monitoring

### 6.11 Performance and Capacity

### 6.12 Operations and Support

### 6.13 Compliance and Privacy

### 6.14 Cost and Resource Sustainability

### 6.15 Launch Governance

| Attribute ID | Stakeholder goal | Scenario | Target | Measurement | Evidence IDs / result | Gap or trade-off |
|---|---|---|---|---|---|---|

## 7. Dependency and Failure-Domain Analysis

| Dependency ID | Source → target | Type / purpose | Criticality | Failure behavior | Fallback | Shared failure domain / blast radius | Evidence IDs | Gap |
|---|---|---|---|---|---|---|---|---|

## 8. Critical Path Verification

| Critical path | Candidate/target | Evidence IDs | Result | Status | Remaining gap |
|---|---|---|---|---|---|

## 9. Blockers and Risks

### PROD-001 — `<title>`

- Domain / Control IDs / Component IDs:
- Observed condition and failure scenario:
- Status:
- Inherent severity / likelihood / score / band:
- Confidence:
- Evidence IDs and quality:
- Existing controls:
- Residual severity / likelihood / score / band:
- Critical release gate: YES / NO
- Impact / blast radius / release implication:
- Required action and dependencies:
- Owner role (if known):
- Target date (if agreed):
- Objective verification criteria:
- Remediation lifecycle state:

## 10. Conditional Risk Acceptance Register

| Risk ID | Residual risk | Compensating control | Accepting authority evidenced | Review/expiry | Monitoring and rollback/suspension trigger |
|---|---|---|---|---|---|

## 11. Remediation Lifecycle and Roadmap

| Finding ID | State | Action | Dependencies | Owner role | Target date | Verification criteria | Verification evidence |
|---|---|---|---|---|---|---|---|

Priority groups: Must fix before release / Must verify before release / Only with explicit risk acceptance / Post-launch improvement.

## 12. Production Launch Plan

- Prerequisites and approvals:
- Deployment sequence:
- Smoke checks and success criteria:
- Monitoring window and alert ownership:
- Communications and support:
- Rollback / containment criteria and authority:
- Known restrictions:

## 13. Final Go / No-Go Rationale

Explain each critical gate, unresolved risk, evidence limitation, accepted risk, and why the verdict follows. Do not use a numeric score as the sole reason.

## 14. Reassessment Evidence Required and History Comparison

- Required evidence for unresolved controls:
- Checks to rerun:
- Findings opened / closed / reopened / accepted / deferred:
- Control status transitions:
- Metric numerator/denominator changes:
- Scope, candidate, environment, or methodology changes:
- Residual risks and next review conditions:

## 15. Report Quality Gate

- [ ] `references/REPORT_QUALITY_GATE.md` completed.
- [ ] Exceptions and failed quality checks are stated.
- [ ] All material claims and verdict elements are traceable to evidence or explicit uncertainty.
