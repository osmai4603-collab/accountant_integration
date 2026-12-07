# Evidence Handling and Safe Execution

## Evidence hierarchy

Use the strongest available evidence and describe its limits:

1. **Observed runtime result:** authorized read-only observation from the target environment, time- and scope-bounded.
2. **Executed test result:** repeatable test output showing behavior in a named environment/revision.
3. **Implementation/configuration:** code, manifests, pipeline definitions, alert rules, or infrastructure definitions.
4. **Operational record:** deployment history, incident record, restore report, monitoring export, or change record.
5. **Procedure/documentation:** runbook, policy, design note, or operator guide.
6. **Inference:** reasoned conclusion from indirect evidence, explicitly labeled as inference.

Different evidence types prove different things. Configuration proves a mechanism is configured, not that it is healthy. Documentation proves an instruction exists, not that it is followed. A test proves only its tested scope and conditions.

## Evidence capture format

For every material item record:

- Evidence ID, such as `EV-001`.
- Claim supported or challenged.
- Source: repository path and line range, sanitized command/output, report, or runtime observation.
- Revision/environment and timestamp, when applicable.
- What it demonstrates.
- What it does not demonstrate.
- Confidence and any caveat.

Prefer small relevant excerpts. Do not paste entire configuration files or logs when a focused excerpt is sufficient.

## Safe inspection defaults

Allowed by default when available and appropriate:

- List repository files and inspect source/configuration/docs.
- Read Git history/status and compare tracked files without changing them.
- Inspect dependency manifests and lockfiles without installing packages.
- Search for operational constructs and configuration references.
- Run established static checks that are known to be read-only and do not execute untrusted project hooks.
- Inspect sanitized, already-provided logs, pipeline results, deployment records, and monitoring exports.

Treat the following as potentially unsafe unless explicitly reviewed and authorized:

- Running arbitrary scripts, package installation, build hooks, migrations, application startup against real dependencies, or test suites with external side effects.
- Commands that connect to databases, cloud accounts, Kubernetes clusters, queues, or external providers.
- `kubectl`, cloud CLI, database, or infrastructure commands even when they appear read-only: confirm context, identity, namespace/account, and permissions first.
- Commands that may reveal environment variables, credentials, customer data, or internal endpoints.

Never perform without explicit, specific authorization:

- Deploy, restart, stop, scale, fail over, or modify live services.
- Write to or mutate databases, queues, object stores, or infrastructure.
- Run load, stress, chaos, penetration, or fault-injection tests against a live environment.
- Delete or overwrite backups, logs, data, or resources.
- Rotate credentials, certificates, or keys.
- Trigger real customer notifications, payments, external jobs, or irreversible workflows.

## Secret and data protection

- Never print or reproduce secret values, access tokens, private keys, passwords, connection strings, or session credentials.
- When inspecting configuration, report the presence and source of a secret reference, not its value.
- Redact user/customer data, personal data, internal hostnames, IPs, and identifiers unless they are essential and safe to include.
- If a secret appears in command output or a file excerpt, do not repeat it; note that sensitive material was detected and recommend secure handling.
- Do not add sensitive raw evidence to generated reports or artifacts.

## Command discipline

Before any command, establish:

1. Is it read-only?
2. Could it contact a live service or external system?
3. Could it expose secrets or personal data?
4. Could it create load, cost, or side effects?
5. Is the execution context (repository, account, namespace, environment) known?

If any answer is uncertain, do not run the command. State the limitation and provide a safe proposed validation procedure.

Record the exact command only if it is safe to disclose. Sanitize output and note the exit status. Avoid claiming a command was run when it was only proposed.

## Runtime verification boundaries

A runtime check must specify:

- Explicit authorization and the permitted scope.
- Target environment and context confirmation.
- Check performed and why it is read-only.
- Timestamp and result.
- Potential blind spots (permissions, sampling, transient state, monitoring delay).

Do not infer global service health from one successful request or one healthy instance. Do not infer restore capability from a backup listing. Do not infer failover readiness without a safe, authorized test or reliable recent evidence.
