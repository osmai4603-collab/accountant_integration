# Phase Exit Criteria and Remediation Lifecycle

## 1. Workflow phase gates

A phase is complete only when its exit criteria are met or each unmet criterion is explicitly recorded as a limitation that blocks or constrains the next phase. Do not claim completion by elapsed effort.

| Phase | Exit criteria |
| --- | --- |
| 1. Establish target | Candidate, target, deployment/operating model, mode, active role, scope/exclusions, operating expectations, and known access limits recorded. Unknowns are assigned controls and owners/roles where known. |
| 2. Build readiness map | Component inventory, critical journeys, dependencies, data stores, failure domains, and applicable domains recorded; coverage matrix has an explicit initial state. |
| 3. Inspect evidence | Applicable controls have status, evidence IDs or explicit evidence gap, evidence quality, and source/target context. Skipped checks and unsafe/unavailable checks are recorded. |
| 4. Verify critical paths | Each applicable critical path has an observed result, evidence, limitations, and status; untested paths remain unverified. |
| 5. Prioritize gaps | Findings have stable IDs, impact/scenario, severity, likelihood or unknown, confidence, affected components, gate implication, and remediation/decision path. |
| 6. Decide readiness | Metrics are reported with denominators; critical gates are evaluated; residual risks and approvals are traceable; verdict follows the decision rules. |
| 7. Reassess (when requested) | Changes are fingerprinted; affected controls are rerun; evidence is appended; findings are verified closed or reopened; residual risk and verdict are recalculated. |

## 2. Phase control

If a phase cannot meet its criteria because of missing access, missing requirements, or missing evidence, record `INCOMPLETE — BLOCKED` or `INCOMPLETE — LIMITED`. Continue with safe work that remains meaningful, but do not imply downstream verification is complete. Escalate only the specific missing information that prevents a defensible decision.

## 3. Remediation record

Use a stable finding ID (e.g. `PROD-001`) throughout its lifecycle. Required fields:

- finding/risk ID and title;
- originating control IDs, component IDs, and evidence IDs;
- observed state and impact scenario;
- severity, likelihood, confidence, inherent/residual risk;
- release gate and current release implication;
- accountable owner role (name only if supplied);
- corrective action and dependencies;
- target date (only if agreed/supplied);
- objective acceptance/verification criteria;
- verification evidence ID and reviewer/result;
- residual risk and acceptance authority/expiry, if applicable.

## 4. Lifecycle states

Use only these states and define transitions explicitly:

- `NEW`: recorded, not yet triaged.
- `TRIAGED`: scope, impact, severity, confidence, and gate relevance assessed.
- `PLANNED`: action, owner role, dependencies, and target agreed or gaps recorded.
- `IN_PROGRESS`: corrective work underway.
- `FIXED_PENDING_VERIFICATION`: change claimed complete; evidence-based verification not yet passed.
- `VERIFIED_CLOSED`: objective criteria passed and closure evidence recorded.
- `ACCEPTED_RISK`: accountable authority explicitly accepted a bounded residual risk with mitigation, expiry/review, and trigger; this is not equivalent to fixed or verified.
- `DEFERRED`: postponed with reason, owner role, review date/condition, and release implication.
- `REOPENED`: previously closed item regressed or verification invalidated the closure.

Only move an item to `VERIFIED_CLOSED` after a reviewer verifies the stated criteria against the relevant candidate/target. A code change or developer assertion alone is insufficient. `ACCEPTED_RISK` does not turn a failed critical gate into a pass.

## 5. Remediation priority

Prioritize critical gate blockers and critical risks first, then high risks, then medium/low improvements. Within a band, consider blast radius, dependency order, reversibility, time sensitivity, and verification effort. Show dependencies between actions; do not assign people or due dates that were not supplied.

## 6. Reassessment and closure

A closure record must state what changed, which checks were rerun, exact evidence IDs, whether regressions were checked, remaining limitations, and residual risk. Keep the original finding and evidence history. Do not delete or silently rewrite an earlier negative result.
