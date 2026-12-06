# Evidence and Reporting Checklist

Use this checklist together with `REPORT_QUALITY_GATE.md`. Each item is a report-integrity requirement; it does not replace technical control verification.

## Scope and coverage

- [ ] Active role, assessment mode, release candidate, target, date, and scope boundaries are stated.
- [ ] Component inventory and coverage matrix exist; critical/high uninspected components are disclosed.
- [ ] Applicable controls and N/A decisions are traceable to stable Control IDs.
- [ ] Repository, live-environment, execution, vendor, and supplied evidence are distinguished.
- [ ] Assessment fingerprint identifies commit/artifact, environment, tool/methodology versions, and limitations.

## Evidence quality and safety

- [ ] Every material finding references Evidence IDs or is explicitly labelled as a hypothesis/unverified risk.
- [ ] Evidence source locator, date, candidate, environment, scope, and collection method are recorded where available.
- [ ] Evidence provenance, integrity, relevance, freshness, and directness are assessed.
- [ ] Contradictory, partial, stale, and inaccessible evidence is disclosed.
- [ ] Secrets, credentials, personal data, and sensitive production values are redacted.
- [ ] No test, deployment, scan, restore, drill, or approval is claimed without evidence it occurred.

## Metrics and risk

- [ ] Every metric shows numerator, denominator, N/A exclusions, and status counts.
- [ ] Verified, partial, unverified, and failed controls are separated.
- [ ] Any weighted index is labelled descriptive and cannot override critical gates.
- [ ] Critical gate verification and unresolved critical/high risks are prominent.
- [ ] Severity, likelihood/unknown, confidence, inherent risk, residual risk, and gate status are distinct.

## Technical assessment and decision

- [ ] Critical dependencies, shared failure domains, fallback behavior, and blast radius are addressed.
- [ ] Applicable quality attributes are connected to stakeholder goals, targets, scenarios, and evidence.
- [ ] Critical paths have results and limitations; repository inspection is not represented as live verification.
- [ ] Critical gates are evaluated before the overall verdict.
- [ ] GO / CONDITIONAL GO / NO-GO rationale is traceable to controls, evidence, and findings.

## Findings and remediation

- [ ] Findings have stable IDs, impact scenario, affected components, required action, and objective verification criteria.
- [ ] Owner roles and target dates are included only when known/agreed.
- [ ] `FIXED_PENDING_VERIFICATION` items are not reported as closed.
- [ ] Accepted risks have explicit accepting authority, mitigation, expiry/review, and trigger.
- [ ] Reassessment needs, evidence for closure, and reopened findings are stated.

## Report consistency

- [ ] Executive decision, dashboard, domain assessments, risk register, roadmap, and final rationale agree.
- [ ] Release restrictions, launch monitoring, rollback/containment, and decision authority are explicit where applicable.
- [ ] Assessment comparisons explain changed scope, denominators, weights, candidate, environment, or methodology.
- [ ] The Report Quality Gate is completed; unresolved failures are called out as limitations and do not support an unjustified GO.
