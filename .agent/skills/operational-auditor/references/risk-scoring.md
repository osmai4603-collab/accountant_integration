# Operational Risk Scoring

## Separate risk dimensions

Score each finding using the dimensions below. Keep confidence separate from severity.

### Impact (1–5)

| Score | Meaning |
|---:|---|
| 1 | Negligible: minor operator inconvenience; no meaningful service or data impact. |
| 2 | Low: limited degradation or small, easily recoverable operational interruption. |
| 3 | Moderate: material degradation or outage for a component/user segment; recoverable with established procedures. |
| 4 | High: major service interruption, significant data-processing disruption, or recovery beyond expected objectives. |
| 5 | Critical: broad or prolonged loss of a critical service, irreversible/catastrophic data impact, or inability to restore a critical operation. |

### Likelihood (1–5)

Base the score on evidence of exposure, frequency, complexity, and existing controls.

| Score | Meaning |
|---:|---|
| 1 | Rare: requires an unusual combination of conditions; strong preventive/detection controls exist. |
| 2 | Unlikely: plausible but not expected in normal operation. |
| 3 | Possible: credible under known workload, dependency, or change conditions. |
| 4 | Likely: conditions occur regularly or controls are weak. |
| 5 | Almost certain: already occurring, repeatedly observed, or triggered by routine operation. |

### Base risk score

`Risk score = Impact × Likelihood` (range 1–25).

| Score | Default priority | Interpretation |
|---:|---|---|
| 20–25 | P0 — Critical | Immediate containment/management attention. |
| 12–19 | P1 — High | Prioritize in the current remediation cycle. |
| 6–11 | P2 — Medium | Schedule with an accountable owner and target milestone. |
| 1–5 | P3 — Low | Track and address proportionately. |

The score informs priority; it does not override judgement. Explain any priority override.

## Priority override rules

Raise to at least P1 when credible evidence shows any of the following:

- No viable restore path for critical data or service state.
- A critical service has no effective way to detect a severe outage.
- A routine release can cause an unrecoverable state transition with no tested recovery route.
- A known recurring failure is not mitigated and continues to affect users or critical processing.

P0 requires credible evidence of active or imminent catastrophic operational impact, or a critical failure already in progress. Do not assign P0 merely because a control is undocumented.

## Confidence (independent of priority)

- **High:** direct, current evidence from the audited revision or authorized runtime checks; competing explanations considered.
- **Medium:** credible configuration or documentation evidence, but behavior is not fully verified or scope is incomplete.
- **Low:** indirect evidence, ambiguous ownership, incomplete repository visibility, or unresolved assumptions.

Low confidence does not automatically reduce potential impact. Label it clearly and recommend validation.

## Exposure and scope modifiers

Describe rather than mechanically multiply:

- Affected service, environment, users, data classes, and operational window.
- Whether the issue affects all deployments or only a specific path.
- Whether compensating controls exist and have been verified.
- Whether the failure is detectable before user impact.
- Whether manual recovery is practical and documented.

## Required risk statement

Write: `If [trigger/condition], then [failure mode] may cause [operational impact] affecting [scope], because [evidence-backed weakness].` Include impact, likelihood, score, priority, and confidence.
