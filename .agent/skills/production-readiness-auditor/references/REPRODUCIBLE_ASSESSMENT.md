# Reproducible Assessment and History Comparison

## 1. Assessment fingerprint

Create an assessment fingerprint so later reviewers can determine what was assessed:

- system/repository identifier and inspected scope;
- branch, commit SHA, tag, artifact/version, and build identifier where available;
- target environment and deployment/configuration revision;
- assessment mode, active role, scope boundaries, and exclusions;
- assessment start/end timestamps and time zone;
- operating system/runtime/tool versions;
- exact checks, commands, pipeline/job IDs, parameters, and sanitized outputs;
- control catalog/checklist revision and metric/risk methodology revision;
- evidence IDs and limitations.

Do not store secrets, personal data, or sensitive environment values in the fingerprint.

## 2. Reproduction record

For each executed check, capture the command or job, prerequisites, inputs, environment, version, exit state, result summary, and known side effects. Prefer immutable logs or reports with stable identifiers. Record hashes for artifacts/reports when available and safe, but do not treat a hash as proof of correctness.

A check is reproducible when another authorized reviewer can follow the recorded procedure in an equivalent controlled context and obtain materially equivalent results. State differences in platform, data, timing, permissions, or external services that may affect reproduction.

## 3. Reassessment protocol

When reassessing:

1. preserve the prior report and assessment fingerprint;
2. identify exact code, artifact, environment, and configuration changes;
3. rerun checks affected by those changes and all mandatory release gates required by policy;
4. do not carry forward `VERIFIED` status automatically when the underlying evidence is stale or affected;
5. add new evidence records rather than overwriting previous evidence;
6. reopen a finding when the fix is incomplete, regressed, or verification fails;
7. document unchanged controls only when prior evidence remains applicable and current.

## 4. History comparison

Compare assessments by stable Control IDs, Component IDs, Finding IDs, and methodology revision. Report:

- status transitions per control;
- findings opened, closed, reopened, accepted, or deferred;
- metric numerator and denominator changes;
- scope/applicability changes and newly discovered components;
- severity, likelihood, confidence, and residual-risk changes;
- evidence freshness and assessment-mode differences;
- critical-gate regressions or improvements;
- release candidate/environment differences.

Never compare percentages alone. Explain changes in denominator, weights, control definitions, or assessment scope. A score increase does not prove readiness improved when critical gates regressed or evidence quality declined.
