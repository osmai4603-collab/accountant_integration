# documentation-auditor

**Version 2.0.0** — a reusable, domain-neutral skill for evidence-led documentation audits with explicit coverage, metrics, dependency analysis, risk triage, and report quality gates.

## Install

Copy the `documentation-auditor` directory into the skill directory supported by your agent environment.

```text
.agent/
└── skills/
    └── documentation-auditor/
        ├── SKILL.md
        └── references/
            ├── AUDIT_CHECKLIST.md
            ├── REPORT_TEMPLATE.md
            ├── METRICS_ENGINE.md
            ├── COVERAGE_MATRIX.md
            ├── DEPENDENCY_ANALYSIS.md
            ├── RISK_SCORING.md
            ├── EVIDENCE_CONFIDENCE.md
            ├── REPORT_COMPLETENESS_GATE.md
            ├── SCALABLE_INSPECTION.md
            ├── EVIDENCE_SANITIZATION.md
            ├── QUALITY_BENCHMARK.md
            └── REMEDIATION_VERIFICATION.md
```

## Use

Invoke `documentation-auditor`, specify role and scope, and state whether the task is audit-only or authorized remediation. Audit-only remains the default. A full audit must produce a coverage matrix, applicable metrics, dependency analysis, evidence confidence, risk rationale, and a completed report gate. If scope cannot be fully inspected, the result must be labeled `PARTIAL`.

## Upgrade notes

This release preserves the original role model, audit dimensions, severity/disposition distinction, workflow intent, and safe-by-default behavior. It adds supporting protocols rather than replacing the skill's foundation. Metrics are not combined into an arbitrary overall score; unknown values are reported as `NOT MEASURED`.

## Portability

The skill does not assume a specific repository, product, language, framework, architecture, industry, or documentation folder name. It selects validation evidence appropriate to the workspace and reports limitations when evidence is unavailable.
