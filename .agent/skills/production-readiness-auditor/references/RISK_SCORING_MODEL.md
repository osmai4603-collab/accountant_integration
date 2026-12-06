# Risk Scoring Model

## 1. Principles

Risk scoring prioritizes attention; it does not replace critical-gate rules or accountable risk acceptance. Score inherent and residual risk separately. Confidence in the evidence is recorded separately and must not be used to make an uncertain high-impact risk appear small.

## 2. Severity (impact) scale

Choose the highest credible impact supported by the system context. Explain the scenario.

| Score | Level | Indicative impact |
| ---: | --- | --- |
| 1 | Negligible | Minor inconvenience; easily corrected; no material data, security, or service impact |
| 2 | Minor | Limited degradation or recoverable local impact; no material business interruption |
| 3 | Moderate | Important capability degraded, limited data/process impact, or meaningful operational effort required |
| 4 | Major | Critical journey or service materially disrupted; significant data exposure/loss, financial, contractual, or regulatory impact plausible |
| 5 | Severe | Systemic or prolonged outage, irreversible/material data loss, broad sensitive-data compromise, or severe safety/legal/business consequence |

Tailor examples to business impact and legal obligations. Do not assert regulatory impact without an identified obligation.

## 3. Likelihood scale

Estimate the likelihood of the defined scenario during the stated exposure period. State the period and basis; if no credible basis exists, mark likelihood `UNKNOWN` and do not invent a numeric score.

| Score | Level | Indicative interpretation |
| ---: | --- | --- |
| 1 | Rare | Requires unusual conditions; no known exposure path or strong preventive controls |
| 2 | Unlikely | Plausible but not expected under normal operating conditions |
| 3 | Possible | Credible scenario with some exposure or relevant history |
| 4 | Likely | Conditions frequently occur or controls are weak/inconsistent |
| 5 | Almost certain | Expected to occur, recurring, or already occurring |

## 4. Inherent risk score and bands

`Inherent Risk Score = Severity × Likelihood` (range 1–25).

| Score | Band | Default handling |
| ---: | --- | --- |
| 1–4 | LOW | Track and address through normal prioritization |
| 5–9 | MEDIUM | Assign owner and target; monitor exposure |
| 10–16 | HIGH | Management visibility and mitigation plan required; may block release depending on gate/impact |
| 17–25 | CRITICAL | Presumptive release blocker; requires effective mitigation or explicitly authorized, defensible alternative under governance |

These are the skill's internal prioritization bands, not an external certification scale. Critical-gate failure can be NO-GO even with a low numeric product.

## 5. Residual risk

After documented controls, assign residual severity and likelihood and calculate `Residual Risk Score = Residual Severity × Residual Likelihood`. Reduce likelihood or severity only when the control is evidenced as effective in the relevant target context. A planned fix, policy, or untested mitigation does not reduce current risk.

Never average multiple risks into one score. Preserve each scenario and the worst credible exposure.

## 6. Confidence and uncertainty

Record confidence independently:

- `HIGH`: direct, current, traceable evidence with adequate scope;
- `MEDIUM`: partial or indirect evidence, or limited scope/currentness;
- `LOW`: hypothesis, weak attribution, stale evidence, or significant unknowns.

Low confidence is not low risk. For a potentially severe scenario with unknown likelihood, flag `UNQUANTIFIED HIGH-IMPACT RISK`, state what is unknown, and obtain the evidence needed to estimate it.

## 7. Priority adjustment

Use these factors to explain sequencing, not as hidden arithmetic:

- blast radius and number/criticality of affected components;
- exploitability/exposure or ease of triggering;
- dependency centrality and shared failure domains;
- detectability and time to containment;
- reversibility and recovery options;
- time sensitivity and change proximity.

Record the rationale for any priority that differs from the score band. Keep severity, likelihood, confidence, priority, and release-gate status as distinct fields.

## 8. Required risk record

Each risk/finding record must include: Risk ID, scenario, affected components, control IDs, evidence IDs, inherent severity/likelihood/score/band, confidence, existing controls, residual severity/likelihood/score/band, gate status, owner role, mitigation, target date if known, acceptance authority if supplied, expiry/review date, and rollback/suspension trigger. Never invent a named owner or approval.
