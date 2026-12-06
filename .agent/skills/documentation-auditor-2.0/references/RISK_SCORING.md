# Documentation Risk Scoring Model

## Separate dimensions

Score risk only when evidence supports the estimate. Rate each factor 1–5 and cite the rationale:

- Likelihood (L): chance the defect will cause an error or harmful reliance within the stated context.
- Impact (I): consequence if relied upon.
- Exposure (E): breadth/frequency of users, workflows, or documents affected.

`Risk Score = L × I × E` (range 1–125).

Use these anchors consistently:

- 1: rare/isolated or negligible
- 2: unlikely/limited
- 3: plausible/moderate
- 4: likely/major
- 5: frequent or near-certain / severe or widespread

Factor-specific reasoning must be included; the anchors are not a substitute for domain context.

## Suggested bands

| Score | Priority band |
| ---: | --- |
| 1–15 | Low |
| 16–35 | Moderate |
| 36–74 | High |
| 75–125 | Critical |

These are default triage bands, not universal safety or compliance thresholds. Calibrate them to the domain and organizational risk policy where available. A credible security, privacy, legal, safety, or data-loss exposure may be escalated regardless of arithmetic score.

## Confidence and uncertainty

Record evidence confidence separately. If likelihood or impact cannot be estimated, use `UNSCored / NEEDS TRIAGE`; do not substitute a guessed midpoint. State assumptions and the owner needed to validate them.

## Report fields

Finding ID, impact statement, L, I, E, score, band, rationale, evidence confidence, mitigation, owner role to assign, dependencies, reversibility, and due-date recommendation (only if requested or policy-defined).

Severity labels in the main skill remain available. Map score bands to severity only after domain calibration; explain any override. Do not equate priority with disposition.
