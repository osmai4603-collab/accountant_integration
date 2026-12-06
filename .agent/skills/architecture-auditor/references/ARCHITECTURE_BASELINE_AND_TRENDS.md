# Architecture Baseline and Trend Analysis

## 1. Purpose and eligibility

Use baseline comparison only when a prior review, metric snapshot, revision, or user-supplied record is available. If not, report `Baseline unavailable`. Never infer historical state from the current repository.

## 2. Baseline identity

Capture these fields for every baseline and current review:

- repository/project identity and root(s);
- commit/revision, branch/tag, or supplied snapshot identity when known;
- review date and scope;
- tools and versions, configuration, commands, filters, and graph/metric definitions;
- component/node inventory and dependency edge semantics;
- exclusions and generated/vendor/test-code treatment;
- environment and validation evidence types;
- coverage matrix and known unavailable areas.

## 3. Comparability gate

Before comparing a metric or count, verify that the following are equivalent or explain the impact of differences:

1. analysis unit and repository scope;
2. graph level, node identity, edge type/direction, and direct/transitive treatment;
3. tool version/configuration and collection method;
4. source revision completeness and generated/vendor/test filters;
5. quality-attribute scenario or workload, when applicable.

Classify each comparison as `Comparable`, `Partially comparable`, or `Not comparable`. Do not interpret a number delta as architectural improvement/regression when the measurement method or scope changed materially.

## 4. Trend analysis

Where comparability is adequate, track:

- metric values and material outliers;
- added/removed components and dependency edges;
- introduced/resolved cycles and boundary crossings;
- coverage changes and newly available evidence;
- finding states: new, unchanged, updated, fixed, verified, reopened, rejected, or deferred;
- change-propagation and churn/co-change signals where history is sufficiently complete;
- changes in quality targets, constraints, or operating context.

Distinguish observed correlation from causation. Explain evidence for each material delta. A lower metric is not automatically better.

## 5. Finding identity across reviews

Reuse a stable finding ID when the underlying root cause and material condition are substantially the same. Create a new ID when the root cause is distinct, even if symptoms look similar. When a finding is fixed, mark `Fixed` until acceptance criteria are verified; do not promote it to `Verified` based solely on a developer statement.

## 6. Trend report template

| Item | Baseline | Current | Comparison status | Delta / interpretation | Evidence / limitations |
|---|---|---|---|---|---|
| Repository revision/date | | | | | |
| Scope/coverage | | | | | |
| Metric or graph | | | | | |
| Dependency cycles/boundaries | | | | | |
| Finding lifecycle | | | | | |
| Quality attribute/scenario | | | | | |

## 7. No-baseline statement

Use: `Baseline unavailable — this review establishes the initial reference point. No historical improvement or regression is claimed.`
