# Operational Auditor

**Version:** 1.0.0  
**Skill name:** `operational-auditor`

An evidence-led software operational audit skill. It evaluates whether a system can be deployed, operated, monitored, supported, recovered, and maintained safely and predictably.

## Scope

The skill covers:

- Runtime lifecycle, startup/shutdown, health and readiness.
- Build, release, deployment, rollback, and environment configuration.
- Logging, metrics, tracing, dashboards, alerts, and incident response.
- Backup, restore, disaster recovery, and continuity.
- Reliability, fault handling, retries, queues, scheduled jobs, and data operations.
- Capacity, performance operations, resource limits, and scaling.
- Operational ownership, runbooks, maintenance, and supportability.

## Boundaries

`operational-auditor` focuses on **how the system is run and recovered**. It does not replace:

- `architecture-auditor` for structural design, boundaries, coupling, and dependency direction.
- A security auditor for threat modeling, vulnerability analysis, and deep security testing.
- A functional auditor for business-rule correctness and feature completeness.
- A performance auditor for detailed benchmarking and profiling.

Operationally relevant overlaps should be recorded and routed to the specialist audit rather than duplicating its full scope.

## Package layout

```text
operational-auditor/
├── SKILL.md
├── README.md
├── VERSION
├── references/
│   ├── audit-workflow.md
│   ├── evidence-and-safe-execution.md
│   ├── finding-taxonomy.md
│   ├── operational-checklist.md
│   ├── operational-metrics-methodology.md
│   └── risk-scoring.md
└── templates/
    ├── operational-audit-plan.md
    └── operational-audit-report.md
```

## Installation

Copy the `operational-auditor` directory into the agent's skills directory, for example:

```text
.agent/skills/operational-auditor/
```

The exact parent directory depends on the agent platform. Keep the internal directory structure unchanged so the references resolve correctly.

## How to invoke

Examples:

- `Use operational-auditor to audit the operational readiness of this repository.`
- `Perform an operational audit covering deployment, observability, backup and recovery.`
- `Audit the production operating model and identify the highest operational risks.`

## Default behavior

- Repository-only audit unless live runtime verification is explicitly authorized.
- Read-only inspection; no repository or environment modifications.
- Every finding requires evidence, operational consequence, risk reasoning, remediation, and acceptance criteria.
- Unknown or unverified controls must not be reported as passing.
- Report language follows the user's language.

## Version notes

### 1.0.0

Initial release with a defined audit workflow, operational domain checklist, evidence and safe-execution protocol, metrics methodology, risk model, finding taxonomy, audit plan, and report template.
