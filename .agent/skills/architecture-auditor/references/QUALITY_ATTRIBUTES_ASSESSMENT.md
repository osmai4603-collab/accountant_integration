# Quality Attributes Assessment

## 1. Purpose

Assess whether the architecture supports the system's evidenced goals and constraints. Do not apply a universal attribute checklist as a scorecard, and do not invent service-level objectives, business priorities, or compliance requirements.

## 2. Discover goals and constraints

Inspect relevant sources such as product/service descriptions, requirements, ADRs, API contracts, operational runbooks, SLOs/SLAs, threat models, deployment configuration, tests, telemetry supplied by the user, and stakeholder statements. Record the source and date/revision where known.

Capture:

- business purpose and critical capabilities;
- users, actors, and external systems;
- critical workflows and data;
- operating environment and deployment constraints;
- legal, contractual, security, privacy, budget, staffing, and technology constraints only when evidenced;
- explicit quality targets, priorities, and trade-offs.

## 3. Quality-attribute status

Assign each relevant attribute one status:

- `Explicit`: directly stated in a source.
- `Inferred`: strongly implied by system behavior/context but not directly specified.
- `Assumed for analysis`: temporary assumption used to explore risk; must be labeled and validated.
- `Unknown`: evidence does not establish the requirement or target.
- `Not applicable`: not relevant to the system or declared review scope; give a reason.

Always record the source and confidence. An inferred or assumed target must never be presented as a stakeholder requirement.

## 4. Quality-attribute scenario

Where practical, describe a scenario using:

| Element | Question |
|---|---|
| Stimulus | What event or condition occurs? |
| Source | Who or what initiates it? |
| Environment | Under what operating conditions? |
| System element | Which service, component, data store, or boundary is affected? |
| Response | What should the system do? |
| Response measure | What measurable threshold or observable outcome defines success? |

If a measurable threshold is unavailable, record it as unknown rather than supplying an arbitrary number.

## 5. Attribute prompts (apply selectively)

- **Availability/reliability/recoverability:** failure domains, restart/recovery behavior, redundancy, retry semantics, data durability, backup/restore evidence.
- **Performance/scalability:** latency/throughput targets, workload shape, bottlenecks, resource bounds, scaling mechanism, measurement evidence.
- **Security/privacy/data integrity:** trust boundaries, identity, authorization, least privilege, sensitive-data flow, integrity invariants, retention, auditability.
- **Modifiability/evolvability:** change isolation, dependency direction, extension points, migration and compatibility costs.
- **Interoperability:** contract ownership, protocol compatibility, schema evolution, integration failure semantics.
- **Testability:** isolated boundaries, deterministic tests, test seams, architecture tests, production-like validation needs.
- **Deployability/operability/observability:** rollout/rollback, configuration, health signals, tracing/logging/metrics, operational ownership when known.
- **Portability:** explicit target environments and dependence on platform-specific capabilities.
- **Usability/accessibility:** include only where user-facing architecture or delivery mechanisms are in scope and evidence supports review.

## 6. Architecture mapping and trade-offs

For each high-priority attribute, map:

1. stated or inferred need and source;
2. relevant scenario and response measure;
3. architecture decision/component/boundary intended to support it;
4. implementation, test, configuration, or runtime evidence;
5. trade-offs and competing attributes;
6. validation gap or demonstrated mismatch.

A trade-off is not automatically a defect. Explain whether it is intentional, acceptable under constraints, or creates an evidenced risk.

## 7. When to create a finding

Create a finding when evidence supports a material mismatch between an established goal/scenario and implemented architecture, a credible risk to a critical capability, or a material validation gap. Missing requirements alone are an `Unknown` or stakeholder question, not automatically an architectural defect.

## 8. Quality-attribute register template

| Attribute / goal | Status | Source | Scenario / response measure | Architectural support / evidence | Trade-off or gap | Confidence |
|---|---|---|---|---|---|---|
