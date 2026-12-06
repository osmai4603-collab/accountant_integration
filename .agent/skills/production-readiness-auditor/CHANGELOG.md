# Changelog

## 2.0.0 — 2026-12-07

Major enhancement of the existing skill; the core technology-neutral production-readiness domains and Go / Conditional Go / No-Go model are retained.

### Added

- Readiness Metrics Engine with explicit denominators, status distribution, evidence coverage, critical-gate coverage, and guarded optional weighting.
- System-component and control coverage matrix with stable identifiers and explicit scope limitations.
- Evidence Registry with provenance, integrity, relevance, freshness, directness, confidence, traceability, and sanitization requirements.
- Technical Inspection Protocol with domain prompts, safe execution tiers, command recording, and missing-capability handling.
- Risk Scoring Model for severity, likelihood, inherent/residual risk, confidence, and prioritization.
- Dependency and failure-domain analysis, including single points of failure, fallbacks, and blast radius.
- Stakeholder-driven Quality Attributes Assessment without invented service objectives or thresholds.
- Assessment fingerprint, reproducibility protocol, reassessment procedure, and history comparison.
- Explicit phase exit criteria and remediation lifecycle states.
- Report Quality Gate and expanded report template/control checklist.

### Changed

- Integrated all new methods into the main workflow, decision framework, safety rules, and required report structure.
- Clarified that metrics are descriptive and can never override failed or unverified critical gates.
- Strengthened evidence traceability, safe inspection, sanitization, and reassessment rules.
- Assigned stable IDs to readiness checklist controls.

### Preserved

- Technology-neutral and deployment-model-neutral scope.
- Existing readiness domains and five-state control status model.
- Assessment-only default behavior and prohibition on destructive production actions.
- Evidence-led GO / CONDITIONAL GO / NO-GO decision framework.
