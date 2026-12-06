# Changelog

## 2.1.0

Additive upgrade based on v2.0.0. Preserves the skill identity, technology neutrality, role selection, evidence-first principles, core review dimensions, and audit-only default. No mandatory third-party tools were added.

### P0 — Workflow and report consistency

- Replaced the duplicated and inconsistently numbered architecture-mapping steps with a single nine-phase workflow and explicit phase outputs.
- Synchronized the required report structure and finding schema with the report template, including scoring rationales, validation state, remediation effort, and lifecycle fields.

### P1 — Assessment rigor and safety

- Added a Reference Usage Protocol that maps supporting documents to workflow phases and defines mandatory versus conditional use.
- Expanded Architecture Metrics into a repeatable measurement methodology with graph scope, definitions, methods, comparability, and interpretation requirements.
- Added Quality Attributes Assessment tied to system goals, constraints, scenarios, and explicit/inferred/unknown requirements.
- Added Evidence Sanitization and Safe Execution rules for untrusted repositories, command side effects, credentials, and sensitive data.
- Added calibrated likelihood/impact anchors, scoring horizon, separate rationales, and guidance for unscorable findings.

### P2 — Continuous and consistent review

- Added Architecture Baseline and Trend Analysis with comparability safeguards.
- Added Standard Finding Examples and a reusable finding quality chain.
- Improved Repository Coverage reporting, including status definitions and safeguards against misleading coverage percentages.

### Compatibility

- Existing invocation patterns and focused roles remain valid.
- Existing reference filenames are retained; new references are additive.
- Missing metrics, unavailable baselines, and inaccessible evidence must be disclosed, never fabricated.
