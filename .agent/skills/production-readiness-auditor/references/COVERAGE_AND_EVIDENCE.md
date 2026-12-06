# Repository Coverage Matrix and Evidence Registry

## 1. Coverage model

Track two separate forms of coverage:

1. **System-component coverage:** whether identified application, runtime, data, infrastructure, pipeline, integration, and operational components were inspected.
2. **Control coverage:** whether applicable readiness controls were assessed and supported by evidence.

Do not use the number of files opened as a proxy for coverage. A component is inspected only when its relevant behavior/configuration has been reviewed and the inspection scope is recorded. A repository inventory is not proof that every component or control was assessed.

## 2. Component criticality

Classify each discovered component using system context:

- `CRITICAL`: failure or compromise can cause severe business disruption, material data loss/exposure, or defeat a critical user journey.
- `HIGH`: failure materially degrades an important capability or its recovery.
- `STANDARD`: limited and recoverable impact within the stated operating model.

Record the reason for the classification. Do not infer criticality from folder size, code volume, or technology choice.

## 3. Required coverage matrix

Create one row per meaningful component or explicitly grouped component set. Use stable IDs such as `CMP-001`.

| Field | Required content |
| --- | --- |
| Component ID | Stable ID, e.g. `CMP-001` |
| Component | Name and concise responsibility |
| Type | Application, module, data store, integration, infrastructure, pipeline, job, operational system, etc. |
| Location | Exact paths, manifests, service names, or environment references |
| Criticality | CRITICAL / HIGH / STANDARD with rationale |
| Owner | Role/person only when evidenced; otherwise UNKNOWN |
| Inspection scope | What was actually reviewed |
| Checks | Control IDs or procedures applied |
| Evidence IDs | Links to Evidence Registry entries |
| Coverage state | INSPECTED / PARTIALLY INSPECTED / NOT INSPECTED / OUT OF SCOPE |
| Limitation | Missing files, access, runtime, vendor data, or reason for exclusion |

Summarize counts by coverage state and criticality. A critical or high component marked `NOT INSPECTED` or `PARTIALLY INSPECTED` must appear in the executive limitations and risk sections.

## 4. Evidence Registry

Assign every evidence item a stable ID such as `EV-001`. A finding or control must cite evidence IDs, not vague references such as "the configuration" or "tests passed".

Required fields:

- `Evidence ID` and concise title;
- source type: repository, execution output, environment, vendor, approval, interview, or supplied report;
- exact source locator: path plus line/range, command/job/test name, report section, dashboard/panel, or record identifier;
- collection timestamp and time zone where available;
- release candidate/commit/artifact and environment to which it applies;
- collection method and tool/version where applicable;
- scope covered and result observed;
- related Control IDs, Component IDs, and Finding IDs;
- evidence quality: `HIGH`, `MEDIUM`, or `LOW`, with rationale;
- limitation, missing context, and sanitization performed.

## 5. Evidence quality

Assess quality across five dimensions:

- **Provenance:** source and collector can be identified.
- **Integrity:** content is original or its transformation is documented.
- **Relevance:** evidence addresses the stated control and target context.
- **Freshness:** evidence is recent enough for the change rate and risk of the control.
- **Directness:** evidence demonstrates operation rather than merely describing intended behavior.

Use `HIGH` only when provenance, integrity, relevance, freshness, and directness are adequate for the claim. Use `MEDIUM` when evidence is useful but has a material limitation. Use `LOW` for indirect, stale, partial, or weakly attributable evidence. Explain the rating; do not calculate false precision.

Freshness has no universal age threshold. Define it relative to the rate of change, volatility, threat, and release lifecycle. For example, a source file may be current at the assessed commit while a quarterly restore drill may still be the latest meaningful restore evidence. State the applicable reasoning.

## 6. Safe handling and redaction

- Never copy credentials, tokens, private keys, personal data, customer records, or sensitive production values into a report.
- Redact secrets while retaining enough context to identify the control and location.
- Do not upload or transmit evidence to external services unless explicitly authorized and permitted.
- Prefer metadata, hashes, excerpts, and sanitized outputs over full sensitive artifacts.
- If safe inspection is not possible, record the limitation and mark the control accordingly; do not bypass access controls.

## 7. Traceability rules

Maintain bidirectional links:

`Component → Control → Evidence → Finding/Risk → Remediation → Verification evidence`.

Every material finding must point to at least one evidence item or be explicitly labelled `HYPOTHESIS / UNVERIFIED RISK`. Every evidence item used for a release decision must identify the control(s) it supports. If evidence contradicts itself, retain both records and explain the conflict; do not silently select the favorable item.
