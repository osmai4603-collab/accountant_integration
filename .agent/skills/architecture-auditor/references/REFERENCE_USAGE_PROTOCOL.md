# Reference Usage Protocol

This protocol prevents supporting documents from becoming detached from the actual audit process. Apply references at the phase where their guidance is needed; do not read every file mechanically when it is irrelevant, but do not skip a mandatory completion control during a full audit.

## Phase-to-reference map

| Workflow phase | Reference | Requirement | Expected use/output |
|---|---|---|---|
| Phase 1 — Scope and context | `SAFE_EXECUTION_PROTOCOL.md` | Mandatory | Establish read-only posture, safe inspection boundary, and sensitive-data handling before commands are run |
| Phase 2 — Goals and quality attributes | `QUALITY_ATTRIBUTES_ASSESSMENT.md` | Mandatory for full audit; focused when relevant | Goals/constraints summary and quality-attribute register |
| Phase 3 — Coverage | `AUDIT_CHECKLIST.md` | Mandatory for full audit | Coverage statuses, inspected evidence, exclusions, gaps |
| Phase 4 — Architecture/dependency map | `DEPENDENCY_ANALYSIS_PROTOCOL.md` | Mandatory when dependency relationships are in scope; normally applicable to full audits | Declared graph, discovered edges, dynamic links, cycles, limitations |
| Phase 5 — Architecture assessment | `QUALITY_ATTRIBUTES_ASSESSMENT.md` | Mandatory for full audit | Attribute-to-decision/evidence mapping and trade-offs |
| Phase 6 — Measurement | `ARCHITECTURE_METRICS.md` | When metrics are useful or requested | Reproducible metric register and comparability statement |
| Phase 6 — Historical comparison | `ARCHITECTURE_BASELINE_AND_TRENDS.md` | Only when a prior baseline exists or comparison is requested | Baseline identity and comparable deltas, or `Baseline unavailable` |
| Phase 7 — Risk calibration | `RISK_SCORING_CALIBRATION.md` | Mandatory for material scored findings | Calibrated likelihood/impact, horizon, rationale, risk index |
| Phase 7 — Finding quality | `STANDARD_FINDING_EXAMPLES.md` | Mandatory as a quality check for material findings | Evidence-to-verification chain; avoid weak/vague findings |
| Phase 7 — Lifecycle | `FINDING_LIFECYCLE.md` | When tracking or comparing findings | Stable IDs and defensible status |
| Phase 8 — Report completion | `AUDIT_CHECKLIST.md` and `REPORT_TEMPLATE.md` | Mandatory for full audit | Completed checklist and synchronized final report |

## Precedence and conflict handling

1. The active user request defines the permitted scope and authorization; do not infer permission for code changes or risky execution.
2. `SKILL.md` defines the role, core rules, workflow, and required report contract.
3. A reference expands the method for its named topic and must not weaken `SKILL.md` safety, evidence, or reporting requirements.
4. `REPORT_TEMPLATE.md` implements the report contract; if a field is absent from the template but required by `SKILL.md`, include the field and update the template as a maintenance correction.
5. `AUDIT_CHECKLIST.md` is a completion gate, not a substitute for source inspection or judgment.

## Required final consistency check

Before a full report is delivered, verify that:

- The declared scope matches the coverage matrix.
- The quality-attribute register reflects sources and uncertainty.
- Metric values can be traced to a method, scope, and revision.
- Dependency conclusions specify graph direction and edge semantics.
- Every material finding has evidence, counter-evidence, risk rationale, and verification criteria.
- The report contains every field required by `SKILL.md` or marks it unavailable/not applicable with a reason.
- Sensitive values are redacted and unapproved side effects were not performed.
