# production-readiness-auditor

**Version:** 2.0.0  
**Release type:** Major enhancement of the existing assessment workflow.

Reusable, technology-neutral agent skill for assessing software production readiness and sustained operational readiness.

## Install

Copy the `production-readiness-auditor` directory into the skills directory supported by your agent environment.

For `.agent/skills/`:

```text
.agent/
└── skills/
    └── production-readiness-auditor/
        ├── CHANGELOG.md
        ├── SKILL.md
        └── references/
            ├── AUDIT_CHECKLIST.md
            ├── COVERAGE_AND_EVIDENCE.md
            ├── DEPENDENCY_AND_QUALITY_ATTRIBUTES.md
            ├── READINESS_CHECKLIST.md
            ├── READINESS_METRICS.md
            ├── REPORT_QUALITY_GATE.md
            ├── REPORT_TEMPLATE.md
            ├── REPRODUCIBLE_ASSESSMENT.md
            ├── RISK_SCORING_MODEL.md
            ├── TECHNICAL_INSPECTION_PROTOCOL.md
            └── WORKFLOW_AND_REMEDIATION.md
```

## Use

Invoke `production-readiness-auditor`, identify the release candidate and target environment, and specify a focused role if required. The default is an assessment-only review and does not modify files or environments.

The skill produces a GO, CONDITIONAL GO, or NO-GO verdict based on applicable release gates and evidence. It distinguishes verified controls from failed and unverified controls, tracks component/control coverage, records an evidence registry, and reports quantitative measures without allowing scores to override critical gates.

## Implemented development priorities

**P0 — Core assessment assurance:** Readiness Metrics Engine; Repository/System Coverage Matrix; Technical Inspection Protocol; Evidence Registry; Risk Scoring Model.

**P1 — Assessment depth and repeatability:** Dependency and Failure-Domain Analysis; Reproducible Assessment Protocol; Phase Exit Criteria; Remediation Lifecycle; Quality Attributes Assessment.

**P2 — Output assurance and longitudinal review:** Report Quality Gate; Assessment History and Comparison.

## What the skill adds

- Readiness metrics with explicit denominators, status counts, and critical-gate coverage.
- Component and control coverage matrix plus evidence registry and traceability.
- Technology-neutral technical inspection protocol and safe execution tiers.
- Consistent severity/likelihood risk scoring with separate evidence confidence and residual risk.
- Dependency/failure-domain analysis and stakeholder-driven quality-attribute assessment.
- Assessment fingerprints, reproducibility, reassessment, and history comparison.
- Phase exit criteria, remediation lifecycle, and report quality gate.

## Portability

The skill does not assume a particular project, industry, language, framework, database, cloud provider, or deployment style. It adapts the assessment to the actual system, risk, data sensitivity, and operating model.

## Important limitations

A repository-only assessment cannot prove live production availability, real-world capacity, restore success, monitoring effectiveness, or operational readiness. Such controls require current environment evidence, executed tests, or rehearsals. Metrics are descriptive assessment aids, not certification, and never replace critical release gates or accountable risk acceptance.
