# Risk Scoring Calibration

## 1. Keep judgments separate

- **Severity** classifies the seriousness of the architectural condition and its credible consequence.
- **Likelihood** estimates the chance of the stated scenario within a declared horizon or next relevant operational/change cycle.
- **Impact** estimates the consequence if that scenario occurs.
- **Confidence** expresses evidence strength and completeness, not probability of occurrence.
- **Risk Index** is `Likelihood × Impact` (1–25), a triage aid. Do not multiply by confidence.

If a score cannot be supported, use `Not scored` and explain what evidence is missing. Do not use false precision.

## 2. Likelihood anchors

| Score | Anchor | Calibration guidance |
|---|---|---|
| 1 — Rare | Requires exceptional or highly unusual conditions | No known ordinary trigger; safeguards or architecture make the scenario difficult to reach |
| 2 — Unlikely | Possible, but not expected in normal operation | Requires uncommon configuration, sequence, or external condition |
| 3 — Plausible | Credible under identifiable conditions | Trigger exists in normal business/technical workflows, though not continuously |
| 4 — Likely | Expected to recur or arise under common conditions | Trigger is frequent, weakly controlled, or already observed in representative evidence |
| 5 — Almost certain | Expected in ordinary operation or repeatedly evidenced | Trigger is inherent in the current path, routinely present, or repeatedly observed; explain evidence |

A past incident alone does not automatically mean likelihood 5. Consider recurrence conditions and whether controls changed.

## 3. Impact anchors

| Score | Anchor | Calibration guidance |
|---|---|---|
| 1 — Negligible | Local inconvenience with trivial recovery | No material data, security, availability, or delivery effect |
| 2 — Limited | Bounded component/user effect | Easily recoverable; limited scope and low recovery cost |
| 3 — Material | Important workflow or component affected | Noticeable service degradation, bounded data correction, or meaningful delivery delay |
| 4 — Major | Critical workflow, multiple components, or substantial operational/security effect | Significant outage/degradation, broad rework, material data exposure/loss, or difficult recovery |
| 5 — Severe/systemic | Core invariant, system-wide capability, or severe trust/data boundary threatened | Systemic outage, unrecoverable/large-scale data corruption/loss, severe security/privacy impact, or major business continuity failure |

Calibrate impact to the system's actual criticality, blast radius, recovery options, and stated goals. Do not assume a financial, safety, regulatory, or public-service impact unless context supports it.

## 4. Scoring horizon and rationale

Declare a horizon appropriate to the review, for example the next 12 months, next release cycle, next major migration, or next relevant transaction/operational cycle. Use the same horizon for likelihood comparisons within the same report when possible.

For each scored finding record:

- scenario and horizon;
- likelihood score and evidence-based rationale;
- impact score and rationale, including affected capabilities/data/users;
- risk index and triage band;
- severity and separate severity rationale;
- confidence and reason;
- blast radius; exposure/detectability if useful;
- important assumptions, existing controls, and residual uncertainty.

## 5. Risk index bands

| Index | Suggested triage | Response guidance |
|---|---|---|
| 1–4 | Low | Track or address through normal improvement work, where relevant |
| 5–9 | Moderate | Plan proportionate remediation; validate material assumptions |
| 10–16 | High | Prioritize and define an accountable mitigation/validation path |
| 17–25 | Critical | Promptly assess containment and decision-maker visibility |

These bands do not mechanically determine severity or priority. A severe low-likelihood scenario may warrant high severity and contingency planning; a frequent low-impact issue may have a moderate score. Explain material deviations from the bands.

## 6. Calibration consistency checks

Before finalizing scores:

1. Ensure the scenario is concrete and evidence-linked.
2. Ensure the likelihood horizon is stated and consistent.
3. Ensure likelihood and impact use the anchors above, not gut feel alone.
4. Check whether controls, exposure, detectability, and recovery materially alter the scenario.
5. Check whether confidence is being incorrectly used as likelihood.
6. Check whether the severity label and risk index are consistent or whether a justified exception is explained.
7. Record `Not scored` when the data does not support a defensible estimate.
