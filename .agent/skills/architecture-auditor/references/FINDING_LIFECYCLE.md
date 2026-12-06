# Finding Lifecycle Reference

| Status | Meaning | Evidence/transition rule |
|---|---|---|
| Open | Identified; no final disposition | Initial state for a validated finding |
| Accepted | Acknowledged for remediation or risk management | Do not infer acceptance from silence |
| In Progress | Work is underway | Use only when explicitly reported or evidenced |
| Fixed | Change reported as implemented; verification pending | A developer statement or change report may support Fixed, not Verified |
| Verified | Acceptance criteria supported by suitable evidence | Require an appropriate diff, test, configuration, or runtime evidence |
| Deferred | Intentionally postponed | Record the supplied rationale and review trigger where known |
| Rejected | Not accepted as valid | Record the supplied rationale; retain evidence that explains rejection |
| Reopened | Previously fixed/verified, but issue recurred or evidence no longer holds | Preserve lineage to the prior ID/state and record new evidence |

## Stable identity

Preserve stable IDs for materially identical root causes across comparable reviews. Create a new ID for a distinct root cause even if the visible symptom is similar. Do not recycle retired IDs for unrelated issues.

## Required tracking fields

Track severity, confidence, risk index/rationale, affected components, quality attribute/boundary, evidence, validation state, and lifecycle status. Record owner, due date, approval, or status only when supplied or directly evidenced; never infer them.

## Cross-review change labels

When comparing audits, classify a finding as `New`, `Unchanged`, `Updated`, `Fixed`, `Verified`, `Reopened`, `Deferred`, or `Rejected` as evidence supports. A change in score alone does not necessarily mean the root cause changed.
