# Operational Metrics and Maturity Methodology

## Principles

1. A metric must have a defined formula, scope, unit, time window, source, and owner or accountable role.
2. Do not derive a metric from missing data. Use `Not measurable` and identify the missing instrumentation or record.
3. Distinguish **coverage** (was it assessed?), **implementation** (is a control present?), **effectiveness** (does it work?), and **outcome** (what operational result is achieved?).
4. Do not compare metrics across services or periods unless definitions and scopes match.
5. Avoid a single aggregate score hiding a critical weakness. Always show domain-level scores and material exceptions.

## Control maturity scale

Assign a maturity level per applicable control, backed by evidence:

| Level | Label | Meaning |
|---:|---|---|
| 0 | Absent | Sufficient evidence shows no control or process exists. |
| 1 | Ad hoc | Informal, person-dependent, inconsistent, or undocumented practice. |
| 2 | Defined | A documented or configured control exists, but execution/effectiveness is not consistently evidenced. |
| 3 | Managed | The control is routinely operated, monitored, owned, and supported by execution evidence. |
| 4 | Measured and improved | Effectiveness is measured over time and improvements are driven by results or incidents. |

Use `Unknown` rather than assigning a numeric level when evidence is insufficient. `Not applicable` is excluded from the applicable-control denominator and must have a rationale. A control can be maturity 2 while its status is `Implemented, unverified`.

## Domain maturity

For a domain with numeric ratings:

`Domain maturity = sum(control maturity levels) / count(numerically rated applicable controls)`

Report the number rated, number unknown, number blocked, and number not applicable alongside the average. Do not present an average if fewer than half of the applicable controls in that domain have numeric ratings; label it `Insufficient evidence` instead.

## Overall maturity

An overall mean may be shown only when:

- The audit covers the core operational domains relevant to the system.
- At least 70% of applicable controls have numeric ratings.
- All critical domains (deployment, observability/incident response, recovery, and runtime reliability, where applicable) have been assessed.

When these conditions are not met, report `Overall maturity: Not scoreable` and explain why. If an overall score is shown, use a simple unweighted mean unless defensible business-criticality weights were supplied. Publish the weights and formula. Never hide low-scoring domains behind an aggregate.

## Coverage indicators

Use separate, explicit ratios:

- **Assessment coverage** = assessed applicable controls / all identified applicable controls.
- **Evidence coverage** = controls with direct evidence / assessed applicable controls.
- **Verified effectiveness coverage** = controls with evidence of successful execution / assessed applicable controls.

Show numerator and denominator. Do not count unknown or blocked controls as passed. State how applicability was determined.

## Suggested operational indicators

Only calculate when reliable source data exists.

| Indicator | Definition / formula | Notes |
|---|---|---|
| Deployment success rate | successful deployments / attempted deployments × 100 | Define what counts as an attempt and a success. |
| Change failure rate | deployments causing rollback, hotfix, or service degradation / total deployments × 100 | State the chosen failure definition. |
| Mean time to restore (MTTR) | total restoration duration / number of qualifying incidents | Define incident start and restoration timestamps. |
| Recovery objective attainment | recovery tests meeting RTO / recovery tests completed × 100 | Compare measured recovery with approved target. |
| Backup job success rate | successful backup runs / scheduled backup runs × 100 | Does not prove backups are restorable. |
| Restore test success rate | successful validated restores / restore tests completed × 100 | Include data/application validation criteria. |
| Alert actionability | alerts leading to a required operator action / alerts reviewed × 100 | Requires a defined review sample and period. |
| Alert noise ratio | non-actionable alerts / alerts reviewed × 100 | Define duplicate, false, and informational alerts. |
| Queue age | age of oldest unprocessed message/work item | Pair with throughput and backlog trend. |
| Job success rate | successful job runs / attempted job runs × 100 | Separate retry attempts from logical runs. |
| Saturation | consumed resource / usable capacity × 100 | Specify resource and measurement window. |
| SLO attainment | compliant measured intervals or events / total eligible intervals or events × 100 | Use the service's approved SLI/SLO definition. |

## Time-based reliability metrics

- **MTTD:** mean time from incident onset to detection. Use only when onset can be reasonably established.
- **MTTA:** mean time from alert/incident creation to acknowledgement. Define acknowledgement event.
- **MTTR:** ambiguous in industry usage; state whether it means restore, repair, resolve, or recover. Prefer `Mean Time to Restore Service` with explicit endpoints.
- **RPO:** maximum tolerable data-loss window, approved by the business/system owner.
- **RTO:** target time to restore a service/process to an acceptable state, approved by the business/system owner.

Never invent RTO/RPO or SLO targets. If no approved value is found, report `Not defined in reviewed evidence`.

## Metric evidence record

For every reported metric capture:

- Name and exact definition.
- Formula and units.
- Service/environment and time window.
- Numerator and denominator, where applicable.
- Data source and query/report reference.
- Missing-data caveats and exclusions.
- Result and interpretation.

## Interpretation safeguards

A high deployment success rate does not prove safe rollback. A high backup job success rate does not prove restore capability. Low incident count may indicate low risk, low detection, or under-reporting. Fast MTTR may conceal frequent incidents. Interpret each indicator with context and supporting evidence.
