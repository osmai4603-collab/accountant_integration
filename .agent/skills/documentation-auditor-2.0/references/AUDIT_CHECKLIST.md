# Documentation Audit Checklist — v2.0

## Scope and inventory

- [ ] Active role, scope, exclusions, and audit mode stated.
- [ ] Recursive inventory reconciled with workspace evidence.
- [ ] Every discovered item has a coverage-matrix row and terminal status or is marked partial.
- [ ] Unsupported, binary, unreadable, blocked, generated, and excluded files are disclosed.
- [ ] Inspection depth is distinguished from metadata-only discovery.

## Governance and content

- [ ] Purpose, audience, authority, status, owner, and freshness assessed where applicable.
- [ ] Exact duplicates distinguished from semantic overlap.
- [ ] Canonical sources proposed with unresolved owner decisions visible.
- [ ] Mixed concerns, stale claims, contradictions, archive value, and placement assessed.
- [ ] Relevant evidence validated; facts, inferences, and recommendations separated.

## Metrics and dependencies

- [ ] Applicable metrics use documented formulas and raw numerator/denominator counts.
- [ ] Unknown values are NOT MEASURED, not silently zero.
- [ ] Internal links, anchors, inbound/outbound references, orphans, cycles, and high-fan-in items checked where feasible.
- [ ] Move/rename/merge/archive/delete impact checked against references and literal path mentions.
- [ ] Limits of external-link checking disclosed.

## Risk and evidence

- [ ] Material findings have stable IDs and exact source locations.
- [ ] Evidence confidence (A/B/C/D/X) is separate from risk.
- [ ] Risk factors and rationale are recorded; unsupported scores are not guessed.
- [ ] Security, privacy, and safety implications considered.
- [ ] Sensitive evidence sanitized; secrets and unnecessary personal data omitted.

## Safe disposition and remediation

- [ ] Keep/update/merge/split/move/archive/delete-candidate decisions explicit.
- [ ] Unique content checked before deletion; replacement checked before archive.
- [ ] Reversible and destructive actions distinguished.
- [ ] No files changed without explicit authorization.
- [ ] Authorized remediation is verified against acceptance criteria and dependencies.

## Report gate

- [ ] All required sections present or N/A with rationale.
- [ ] Counts, coverage matrix, metrics, checklist, and report are consistent.
- [ ] Limitations, open decisions, and residual risks stated.
- [ ] Completion status is PASS, PARTIAL, or FAIL based on REPORT_COMPLETENESS_GATE.md.
