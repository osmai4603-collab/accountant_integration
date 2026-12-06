# Report Completeness Gate

Run before labeling a full audit complete.

## Required gate checks

- [ ] Role, scope, exclusions, mode, audit date, and repository revision (if available) stated.
- [ ] Inventory reconciled with coverage matrix; every in-scope item has a terminal status.
- [ ] Inaccessible, unreadable, blocked, and excluded files disclosed with reasons.
- [ ] All applicable audit dimensions assessed or marked not applicable with rationale.
- [ ] Every material finding has a stable ID, exact evidence location, confidence label, and risk rationale.
- [ ] Metrics include formulas, raw counts, denominators, exclusions, and limitations.
- [ ] Dependency checks and their untested boundaries disclosed.
- [ ] Contradictions show both claims and the authority/evidence status.
- [ ] Recommendations distinguish reversible from destructive actions and identify owner decisions.
- [ ] All 16 required report sections are present for a full audit, or explicitly marked `N/A` with reason.
- [ ] Acceptance criteria are testable and linked to findings or governance requirements.
- [ ] Evidence has been sanitized; no credentials, secrets, or unnecessary personal data appear.
- [ ] Checklist and report agree on counts, statuses, and finding IDs.

## Result

- `PASS`: all mandatory checks satisfied; limitations are disclosed and do not invalidate declared scope.
- `PARTIAL`: one or more mandatory checks incomplete, scope not fully inspected, or required evidence unavailable.
- `FAIL`: report contains unsupported material claims, concealed scope gaps, unsafe evidence disclosure, or inconsistent counts.

A partial audit may still be useful. Never relabel it complete to satisfy a deadline. List blocking items and the minimum work needed to pass.
