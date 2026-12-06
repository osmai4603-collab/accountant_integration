# Readiness Metrics Methodology

## Purpose and guardrails

Use this method to quantify the state and coverage of an assessment without allowing a score to override critical release gates. Metrics describe the evidence observed for a defined release candidate, target environment, and assessment date. They are not universal maturity grades or a substitute for the Go / Conditional Go / No-Go decision.

Never publish a single readiness percentage without its denominator, status breakdown, scope, exclusions, and evidence limitations. Do not compare scores when scope, control applicability, weighting, or assessment mode materially differs without explicitly normalizing and explaining the difference.

## Control-level data required

Every assessed control should have:

- stable `Control ID`;
- domain and control statement;
- applicability (`APPLICABLE` or `NOT APPLICABLE`) and rationale when excluded;
- criticality (`CRITICAL`, `HIGH`, `STANDARD`);
- status from the five-state Readiness Status Model;
- evidence IDs and evidence quality;
- release-gate flag (`YES` / `NO`);
- assessor notes and known limitations.

## Core measures

Let `A` be the count of applicable controls. Exclude `NOT APPLICABLE` controls from all denominators. Report `A` explicitly; if `A = 0`, report the metric as `N/A`, never as 0% or 100%.

1. **Verified Control Rate** = `VERIFIED / A × 100`.
2. **Partial Verification Rate** = `PARTIALLY VERIFIED / A × 100`.
3. **Unverified Rate** = `NOT VERIFIED / A × 100`.
4. **Failed Control Rate** = `FAILED / A × 100`.
5. **Evidence Coverage Rate** = `(VERIFIED + PARTIALLY VERIFIED + FAILED) / A × 100`. This measures whether a conclusion has been reached from evidence; it does not mean the control passed.
6. **Critical Gate Verification Rate** = `VERIFIED critical applicable gates / all applicable critical gates × 100`. Show the numerator and denominator. Any critical gate that is failed or not verified remains a decision blocker unless a documented, genuinely applicable alternative control is accepted by the accountable authority.
7. **Domain status distribution** = status counts by domain; do not collapse this distribution into an unqualified average.

## Optional weighted conformance index

When a stakeholder needs a compact trend indicator, calculate a weighted conformance index only alongside the measures above:

- `VERIFIED = 1.0`
- `PARTIALLY VERIFIED = 0.5`
- `NOT VERIFIED = 0.0`
- `FAILED = 0.0`
- `NOT APPLICABLE = excluded`

Suggested control weights: `CRITICAL = 5`, `HIGH = 3`, `STANDARD = 1`.

`Weighted Conformance Index = Σ(status value × control weight) / Σ(applicable control weights) × 100`.

This index is descriptive only. It must never neutralize a failed or unverified critical release gate, a critical security/data-integrity issue, or an unacceptable risk. State that the weights are the skill's assessment convention and are not a regulatory or industry certification scale. If no justified criticality assignment exists, omit the index rather than inventing weights.

## Domain roll-up

For each domain, report:

- applicable controls and excluded controls;
- status counts;
- verified rate and evidence coverage rate;
- critical/high unresolved controls;
- evidence limitations;
- domain conclusion and release implication.

A domain cannot be labelled `VERIFIED` merely because its percentage is high. Its conclusion must reflect control criticality, control dependencies, and the quality/currentness of evidence.

## Trend rules

Compare assessments only when the release candidate, target, scope, applicability rules, and metric definitions are known. Explain additions, removals, reclassifications, and changes in weights. Show absolute counts as well as percentages so denominator changes cannot disguise regression. A higher index is not necessarily an improvement if critical gates regressed.
