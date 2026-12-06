# Standard Finding Examples

These examples are synthetic format demonstrations, not assertions about any repository. Replace all illustrative paths, symbols, values, and scenarios with evidence from the audited project.

## 1. Required finding chain

`evidence -> observed condition -> affected boundary/quality attribute -> scenario -> consequence -> recommendation -> verification criteria`

A material finding should contain:

- stable ID and concise, outcome-focused title;
- evidence classification (Confirmed finding / Strong inference / Risk hypothesis);
- severity, confidence, lifecycle status;
- likelihood, impact, risk index, scoring horizon, and separate rationales (or `Not scored` with reason);
- affected components and quality attribute/boundary;
- observed condition with exact paths/symbols/lines where available;
- counter-evidence considered and limitations;
- credible failure/change scenario and consequence;
- proportionate recommendation, trade-offs, migration risks;
- measurable verification/acceptance criteria;
- validation state and remediation effort where estimable.

## 2. Example of a well-formed finding (illustrative only)

### ARCH-001 — Application policy depends directly on a replaceable external adapter

- **Evidence classification:** Confirmed finding
- **Severity:** Medium
- **Confidence:** High
- **Lifecycle status:** Open
- **Likelihood:** 3/5 — the application workflow uses the same concrete adapter in the current composition path; horizon: next adapter replacement or provider change.
- **Impact:** 3/5 — provider-specific behavior may require changes across application policy and tests, with a bounded workflow impact.
- **Risk Index:** 9/25 (Moderate)
- **Affected components:** `Application/InvoiceHandler`; `Infrastructure/LegacyBillingClient`
- **Quality attribute/boundary:** Modifiability and application/infrastructure boundary
- **Observed condition:** The handler constructs and calls the concrete billing client directly rather than depending on an application-owned contract.
- **Evidence:** Illustrative `src/Application/InvoiceHandler.cs`, constructor and `SubmitInvoice` call; confirm exact lines in the real repository.
- **Counter-evidence considered:** Search composition roots, interfaces, adapters, feature flags, and tests for an alternate provider path. No alternate path is assumed absent unless those areas were inspected.
- **Scenario:** A billing provider change requires updates to application policy code and its tests because provider-specific request/response types are used directly.
- **Impact:** Increased change coupling and reduced ability to test policy independently of the provider adapter.
- **Recommendation:** Introduce an application-owned billing port only if provider changeability or independent testing is a real project need; keep provider mapping in the infrastructure adapter. Avoid adding abstraction if the provider is intentionally fixed and the current boundary is acceptable.
- **Verification criteria:** Application policy compiles and tests against the owned contract; provider-specific types remain within the adapter; an adapter contract test verifies mapping and failure translation.
- **Validation state:** Static evidence only
- **Remediation effort:** M (estimate; validate against the actual codebase)

## 3. Weak finding — do not use

> “The project has bad architecture because controllers are too large. Apply Clean Architecture.”

Why it is weak:

- no exact evidence or affected behavior;
- no concrete responsibility boundary;
- no scenario or consequence;
- no system goal or constraint;
- prescribes a style without demonstrating need;
- no counter-evidence, confidence, risk rationale, or verification criteria.

Rewrite only if source inspection demonstrates a real issue, for example duplicated policy, cross-boundary persistence ownership, or a material failure/change consequence.

## 4. Hypothesis example

When a dependency appears to be dynamically loaded but its registration path is unavailable, do not report a confirmed forbidden dependency. Record a `Risk hypothesis`, name the static evidence, state the uninspected registration/configuration paths, assign confidence accordingly, and specify the exact runtime or composition evidence needed to validate it.
