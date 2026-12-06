# Report Quality Gate

Run this checklist before issuing a full assessment report. A failed item must be corrected or explicitly documented as a limitation. Critical traceability or verdict-integrity failures prevent a final `GO` recommendation.

## Scope and coverage

- [ ] Active role, assessment mode, candidate, target, assessment date, and scope boundaries are explicit.
- [ ] Component coverage matrix exists; critical/high uninspected or partially inspected components are disclosed.
- [ ] Applicable controls, excluded controls, and exclusion reasons are identifiable.
- [ ] Repository, environment, and supplied evidence are distinguished.

## Metrics and risk

- [ ] Metrics show numerator, denominator, counts by status, and exclusions.
- [ ] `NOT VERIFIED` is not represented as a pass; N/A controls are excluded from denominators.
- [ ] Any weighted index is clearly labelled descriptive and cannot override gates.
- [ ] Risks show scenario, severity, likelihood or unknown, confidence, inherent/residual risk, and gate status.
- [ ] Critical gate failures/unverified controls are visible in the executive decision.

## Evidence and traceability

- [ ] Every material claim links to Evidence IDs with source locator and relevant candidate/target context.
- [ ] Material findings have evidence or are explicitly labelled as hypotheses/unverified risks.
- [ ] Evidence quality and freshness limitations are explained.
- [ ] Secrets, credentials, personal data, and sensitive production values are redacted.
- [ ] Contradictory evidence and unavailable capabilities are disclosed.

## Technical and operational coverage

- [ ] Critical dependencies and relevant failure domains are identified.
- [ ] Applicable quality attributes are tied to stakeholder goals, targets, and verification evidence; unspecified targets are stated.
- [ ] Critical paths are assessed without implying static evidence proves live behavior.
- [ ] Phase exit criteria are met or gaps are recorded.

## Findings and remediation

- [ ] Findings use stable IDs and include impact, required action, owner role where known, and objective verification criteria.
- [ ] Remediation state is accurate; fixed items pending verification are not closed.
- [ ] Accepted risks show explicit accepting authority, mitigation, expiry/review, and trigger; no approval is invented.
- [ ] Reassessment requirements and evidence needed for closure are stated.

## Verdict and report consistency

- [ ] Verdict follows critical-gate rules, not a numerical average.
- [ ] Executive summary, dashboard, findings, risk register, roadmap, and final rationale agree.
- [ ] Release restrictions, staged rollout conditions, monitoring, rollback/containment, and decision authority are explicit where applicable.
- [ ] Scope and methodology differences are disclosed when comparing assessments.
