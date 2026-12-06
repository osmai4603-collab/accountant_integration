# Architecture Metrics Methodology

Metrics are diagnostic signals, not grades. Select a metric only when it answers a relevant review question and can be measured with defensible scope. Never invent values or present a tool's output as unquestionable truth.

## 1. Measurement contract

For every metric, record:

- **Question:** what architectural question is being investigated.
- **Unit/scope:** workspace, project, package/module, component, service, or another explicitly named unit.
- **Graph model:** node identity, edge types, direction (`consumer -> dependency`), and whether direct, transitive, static, or runtime edges are included.
- **Method:** tool and version, command/configuration, or manual procedure.
- **Context:** repository revision, date, included paths, exclusions, generated/vendor/test code treatment, and relevant filters.
- **Result:** raw count/value, formula and inputs for derived values, units, and whether measured, estimated, qualitative, or `Not measured`.
- **Interpretation:** outliers, local context, expected responsibility, quality attributes affected, and credible change/failure scenario.
- **Limitations:** incomplete dynamic edges, unsupported language features, incomplete history, tool blind spots, or sampling constraints.

Do not compare results unless analysis unit, graph model, filters, tool behavior, and repository context are sufficiently equivalent.

## 2. Dependency-based metrics

Define components consistently before calculating. For a target component `C` in a directed graph whose edges are `consumer -> dependency`:

- **Afferent Coupling (Ca):** number of distinct other components that depend directly on `C` (incoming consumers). State whether transitive dependents are excluded; default to direct edges.
- **Efferent Coupling (Ce):** number of distinct components that `C` directly depends on (outgoing dependencies). Default to direct edges.
- **Instability (I):** `Ce / (Ca + Ce)`. Report `N/A` when the denominator is zero. Values nearer 0 indicate more incoming than outgoing dependencies; values nearer 1 indicate more outgoing than incoming dependencies. This is descriptive, not inherently good or bad.
- **Fan-in / Fan-out:** count distinct incoming/outgoing neighbors for a declared edge type and graph level. Do not mix call edges with package import edges in one result.
- **Dependency cycles:** report strongly connected components and participating nodes; distinguish a cycle count from the number of components participating in cycles. State graph model and cycle detection method.
- **Abstractness:** abstract types/interfaces divided by total in-scope types, only when the language's abstraction model and type inventory make this meaningful. State classification rules; otherwise `N/A`.

## 3. Change and cohesion signals

- **Change propagation:** select and describe a representative change scenario, identify the changed component, and trace components likely to require modification through evidenced dependencies. Report the scenario and the traversal rule; do not claim a universal propagation score.
- **Cohesion:** assess qualitatively using responsibility focus, shared reasons to change, internal collaboration, and data ownership. Do not invent a numeric cohesion metric unless a named, validated method is defined and its inputs are available.
- **Churn:** report commits or changed lines only with a declared time window, repository revision, rename handling, and generated/vendor-code exclusions. Churn is not proof of poor design.
- **Co-change:** define the file/component mapping, time window, commit inclusion rules, and association method. Co-change indicates possible change coupling, not causation. Use only when history is sufficiently complete.

## 4. Collection procedure

1. Define the review question and choose the smallest useful analysis unit.
2. Inventory source roots, build targets, generated code, tests, and external/vendor dependencies.
3. Declare edge semantics and filters before collecting data.
4. Use a suitable tool or reproducible manual method; inspect tool output against source for known false positives.
5. Save the command/configuration and tool version in the report, but do not include secrets or sensitive output.
6. Record exclusions and unresolved dynamic/runtime relationships.
7. Validate suspicious outliers by tracing actual use, registration, and representative flows.
8. Compare with a baseline only after applying the comparability checks in `ARCHITECTURE_BASELINE_AND_TRENDS.md`.

## 5. Interpretation rules

- High coupling, centrality, fan-in, or fan-out is an investigation trigger, not automatically a defect. A stable shared service or intentional orchestration component may legitimately be central.
- Low coupling can hide excessive indirection, duplicated logic, or runtime coupling not visible in static imports.
- An instability value is meaningful only with clear component boundaries and graph direction.
- A cycle is more consequential when it crosses ownership/layer/context boundaries or obstructs independent change/build/test.
- Metrics should be connected to a quality attribute and a concrete consequence before becoming a finding.
- Use local outliers and trends rather than universal thresholds. If a project-specific threshold exists, cite its source and explain its applicability.

## 6. Suggested metric record

| Field | Value |
|---|---|
| Metric / question | |
| Analysis unit and scope | |
| Graph nodes and edge semantics | |
| Formula / definition | |
| Tool, version, command, or manual method | |
| Repository revision and date | |
| Filters / exclusions | |
| Result / inputs | |
| Status (measured / estimated / qualitative / Not measured / N/A) | |
| Interpretation and related quality attribute | |
| Baseline comparability / delta | |
| Limitations | |
