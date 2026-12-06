# architecture-auditor

Reusable, technology-neutral skill for independent, evidence-based software architecture reviews. It includes a deterministic audit workflow, quality-attribute assessment, repository coverage, dependency analysis, repeatable metrics, calibrated risk scoring, safe evidence handling, baseline comparison, finding lifecycle tracking, and decision-oriented reporting.

## Install

Copy the `architecture-auditor` directory into the skill directory supported by your agent environment. For example:

```text
.agent/
└── skills/
    └── architecture-auditor/
        ├── SKILL.md
        └── references/
```

Keep the `references/` directory beside `SKILL.md`; the skill explicitly relies on these documents for consistent execution.

## Use

Invoke `architecture-auditor` and request a full or focused architecture review. The default mode is read-only and audit-only. Code changes, external network access, package installation, or potentially mutating execution require explicit authorization and a safe target.

## Reference files

| Reference | Purpose |
| --- | --- |
| `REFERENCE_USAGE_PROTOCOL.md` | Defines which reference to apply at each workflow phase |
| `AUDIT_CHECKLIST.md` | Full-audit completion and quality gate |
| `REPORT_TEMPLATE.md` | Canonical report structure and finding schema |
| `ARCHITECTURE_METRICS.md` | Metric definitions, collection, interpretation, and comparability |
| `DEPENDENCY_ANALYSIS_PROTOCOL.md` | Static and dynamic dependency discovery |
| `QUALITY_ATTRIBUTES_ASSESSMENT.md` | Goals, constraints, scenarios, and trade-offs |
| `RISK_SCORING_CALIBRATION.md` | Likelihood/impact anchors and scoring calibration |
| `SAFE_EXECUTION_PROTOCOL.md` | Evidence sanitization and repository execution safety |
| `ARCHITECTURE_BASELINE_AND_TRENDS.md` | Comparable snapshots and trend analysis |
| `STANDARD_FINDING_EXAMPLES.md` | Good/bad finding patterns and a reusable example |
| `FINDING_LIFECYCLE.md` | Stable IDs, states, and verification rules |

## Portability

The skill makes no assumptions about project name, industry, language, framework, deployment platform, or architectural style. It discovers architecture from available evidence and reports uncertainty rather than inventing missing facts. No third-party tool is mandatory.

## Version

Architecture Auditor v2.1.0 — additive upgrade; retains the v2.0.0 audit-only posture and core review dimensions while improving workflow determinism, measurement repeatability, safety, calibration, and reporting consistency.
