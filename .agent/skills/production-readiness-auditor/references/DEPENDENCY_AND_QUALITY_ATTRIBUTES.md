# Dependency Analysis and Quality Attributes Assessment

## 1. Dependency inventory and graph

Identify dependencies at the level needed to explain service behavior and failure propagation:

- runtime/service/module dependencies;
- synchronous APIs and asynchronous messages/jobs;
- databases, caches, object/file storage, and shared state;
- identity providers, secrets/certificate services, DNS, network, and infrastructure;
- external vendors, payment/notification/analytics services, and hosted platforms;
- build-time dependencies, registries, runners, and artifact repositories;
- operational dependencies such as monitoring, paging, backups, and support providers.

Create a directed graph or table with `Dependency ID`, source component, target component, interaction/protocol, criticality, purpose, timeout/retry behavior, data exchanged/classification, failure behavior, fallback, owner/provider, evidence IDs, and known limitations. Distinguish runtime dependencies from build-time and operational dependencies.

## 2. Failure-domain and impact analysis

For each critical dependency, determine:

1. What user/business capability depends on it?
2. Is it mandatory or optional for the critical journey?
3. What happens on timeout, rejection, stale data, partial response, or total outage?
4. Are retries bounded and safe? Is the operation idempotent?
5. Is there a fallback, queue, cache, manual procedure, or degraded mode?
6. Does the dependency share a region, account, credential, network, cluster, operator, or provider failure domain with other critical components?
7. Can operators detect and isolate the failure?
8. What is the blast radius and recovery path?

Identify single points of failure and correlated failures. Do not assume vendor redundancy or high availability without evidence. Record provider claims as vendor evidence, not as independently tested facts.

## 3. Dependency criticality

Use `CRITICAL`, `HIGH`, or `STANDARD`, with a short rationale based on user journey, data, recovery, and business impact. Flag dependencies with no tested fallback, unclear ownership, external quota constraints, or shared credentials/failure domains.

## 4. Quality attributes assessment

Translate actual stakeholder goals into measurable or testable attributes. Do not invent targets. For each applicable quality attribute, capture:

| Field | Description |
| --- | --- |
| Attribute ID | Stable ID, e.g. `QA-REL-01` |
| Attribute | Reliability, availability, performance, security, recoverability, operability, maintainability, compatibility, privacy, scalability, etc. |
| Stakeholder goal | What outcome matters and to whom |
| Scenario | Stimulus, operating condition, expected response, and measurable result |
| Target | Explicit threshold/objective, or `NOT SPECIFIED` |
| Measurement | SLI, test, inspection, drill, or other verification method |
| Evidence IDs | Direct evidence and date/context |
| Result | Measured result or `NOT VERIFIED` |
| Gap / trade-off | Shortfall, assumption, or conflict with another attribute |
| Owner | Accountable role only when evidenced |

Examples of scenarios include dependency outage, peak workload, credential compromise, restore after data loss, deployment failure, increased data volume, or operator handover. Adapt these to the system; do not force every example.

## 5. Trade-offs and release implications

Document material trade-offs, for example availability versus consistency, performance versus cost, security versus operational friction, or maintainability versus delivery speed. Explain which stakeholder goal is prioritized and who has authority to accept the trade-off. An unspecified SLO/RPO/RTO is a requirements gap; do not silently substitute generic targets.

## 6. Required outputs

Include a dependency map/list and quality-attribute matrix in full assessments. Highlight critical dependencies without fallback, shared failure domains, quality attributes with unspecified targets, and evidence that cannot establish the claimed outcome.
