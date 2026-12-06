# Independent Software Architecture Review

> Project / repository: `<name>`  
> Revision / commit: `<revision or unknown>`  
> Review date: YYYY-MM-DD  
> Active role: Independent Software Architecture Auditor  
> Scope: `<scope>`  
> Review mode: Audit-only / Authorized remediation  
> Baseline: `<revision/date or Baseline unavailable>`

## 1. Executive Assessment

- Overall assessment:
- Observed architecture (evidence-based; do not infer style without support):
- Critical / High / Medium / Low / Informational finding counts:
- Highest risks and decisions required:
- Scope limitations and uninspected areas:
- Safe-execution limitations:

## 2. System Goals and Quality Attributes

- Purpose and critical capabilities:
- Users/actors and external context:
- Constraints and operating environment:

| Attribute / goal | Status (Explicit / Inferred / Assumed / Unknown / N/A) | Source | Scenario / response measure | Architectural support / evidence | Trade-off or gap | Confidence |
|---|---|---|---|---|---|---|

## 3. Repository Coverage Matrix

| Area | Expected scope | Status | Evidence inspected | Exclusions / gaps | Reason / limitations |
|---|---|---|---|---|---|

Coverage note: Coverage is not a quality score. Any percentage must define its denominator and comparability; otherwise do not calculate one.

## 4. System and Architecture Map

- Components and responsibilities:
- Entry points and runtime units:
- Composition roots and lifecycle:
- Data stores and ownership:
- External systems and interfaces:
- Critical flows:
- Dependency graph level / node identity / edge semantics:
- Dependency direction (`consumer -> dependency`):
- Unresolved dynamic/runtime links:

## 5. Demonstrated Architecture Strengths

| Strength | Evidence | Practical value / quality attribute supported |
|---|---|---|

## 6. Architecture Metrics and Baseline / Trends

| Metric / question | Scope and graph model | Definition / formula | Method/tool/version | Date/revision | Result/status | Interpretation | Baseline comparability / delta | Limitations |
|---|---|---|---|---|---|---|---|---|

Mark unavailable measurements `Not measured`; mark non-applicable metrics `N/A` with a reason. If no usable baseline exists, state: `Baseline unavailable — this review establishes the initial reference point. No historical improvement or regression is claimed.`

## 7. Findings

### ARCH-001 — `<outcome-focused title>`

- Evidence classification: Confirmed finding / Strong inference / Risk hypothesis
- Severity: Critical / High / Medium / Low / Informational
- Confidence: High / Medium / Low — rationale:
- Lifecycle status: Open / Accepted / In Progress / Fixed / Verified / Deferred / Rejected / Reopened
- Likelihood (1–5):
- Likelihood horizon and rationale:
- Impact (1–5):
- Impact rationale:
- Risk Index (Likelihood × Impact, 1–25): `<value or Not scored>`
- Risk triage band and rationale for any deviation:
- Blast radius:
- Exposure (where useful):
- Detectability (where useful):
- Remediation effort: XS / S / M / L / XL / Not estimated — rationale:
- Validation state: Static evidence only / Test evidence / Local runtime verified / Staging verified / Production evidence supplied / Not validated
- Affected components:
- Quality attribute / boundary affected:
- Observed condition (facts, not interpretation):
- Evidence (paths, symbols, line ranges where available; redact sensitive values):
- Counter-evidence considered:
- Exclusions / limitations / unresolved assumptions:
- Failure or change scenario:
- Architectural consequence / impact:
- Recommendation (cause, trade-offs, containment/remediation):
- Migration / compatibility risks:
- Verification / acceptance criteria:

## 8. Responsibility Boundary Analysis

## 9. Coupling and Cohesion Analysis

## 10. Dependency and Layering Analysis

## 11. Domain, Data, and Integration Boundary Analysis (where applicable)

## 12. Runtime Lifecycle and Operational Architecture (where applicable)

## 13. Reliability, Security, and Safe-Execution Considerations

- Sensitive evidence sanitized: Yes / No / N/A
- Commands actually run (purpose, environment, date, result):
- Checks not run and why:
- No unapproved side effects performed: Yes / No (explain any exception)

## 14. Testability and Architecture Fitness

## 15. Documentation-to-Code Drift

## 16. Prioritized Remediation Roadmap

| Priority | Finding ID(s) | Recommended action | Dependencies | Effort | Owner (only if supplied) | Verification |
|---|---|---|---|---|---|---|

## 17. Change and Migration Risks

## 18. Unknowns and Required Validation

## 19. Final Architecture Verdict

- What is sound:
- What is fragile:
- What blocks confidence/readiness:
- What should be addressed first:
- Important trade-offs accepted or requiring a decision:
