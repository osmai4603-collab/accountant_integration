# ARD-P7-02 — UFIS 1-to-0 / 1-to-N Reconciliation

## Decision

Reconciliation now evaluates an inbox parent against its persisted derivation
decision, derived financial events, posting-set members, and engine submissions.
The semantic `SubIdempotencyKey` is the join identity; sequence numbers are not
used to match child postings.

## Reconciliation outcomes

- `NO_FINANCIAL_IMPACT` is accepted only when the parent has a zero-count
  derivation decision with nonblank rule ID, rule version, reason code, and
  knowledge-release ID. Missing or incomplete evidence is reported as
  `UNSUBSTANTIATED_NO_IMPACT`.
- A fully posted N-event parent is complete only when every expected child has
  a semantically matching command, `POSTED` state, a confirmed engine entry ID,
  and matching amount/currency. The persisted command lines are checked for
  account IDs, transaction currency and amount, balanced debit/credit totals,
  and consistent dimensions.
- `PENDING` and `DEFERRED` child states remain distinct from missing children.
  An incomplete posting set with some confirmed entries is reported as
  `PARTIAL_N_EVENT_MISMATCH`, with expected/posted counts, parent/set state,
  posting policy, and policy disposition persisted on the item.
- Under ADQ-07, an `INDEPENDENT` set in `PARTIALLY_POSTED` state is labelled
  `EXPECTED_PARTIAL` for monitoring; an atomic partial or inconsistent parent
  state/policy remains explicitly classified as a policy violation or mismatch.
- Reconciliation items retain knowledge-release, rule, and mapping versions
  for historical interpretation.

## Persistence and evidence boundary

`engine_submissions` is matched only by the child's semantic idempotency key.
UFIS posting-set members are also read because P6 records the confirmed
per-child engine entry and lifecycle state there. A `POSTED` state without a
nonblank engine entry ID is not treated as confirmed. Account and dimension
checks validate the stored immutable JournalDraft command; the integration
database does not independently store the engine's posted journal lines.

Migration `000007_p7_reconciliation_items` adds the discrepancy types and
version/policy/count metadata needed for this audit trail.

## Validation

Unit coverage includes evidence-backed zero impact, missing no-impact
evidence, complete N-event posting, a 3-of-5 independent partial set, pending
versus deferred, account evidence validation, and the existing P4 regression
cases. PostgreSQL integration coverage loads semantic children and engine
submissions and verifies persisted partial-reconciliation metadata when
`INTEGRATION_DB_DSN` is configured.
