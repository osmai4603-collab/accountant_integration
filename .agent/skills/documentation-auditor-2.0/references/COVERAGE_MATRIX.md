# Repository Documentation Coverage Matrix

## Required per-item fields

Maintain a row for every discovered in-scope file or explicitly grouped non-file resource:

| Field | Meaning |
| --- | --- |
| Path / stable identifier | Exact repository-relative path or resource ID |
| Format / size | Detected type and size when available |
| Status | One of the controlled states below |
| Inspection depth | Metadata, headings, full content, claim validation, link validation |
| Classification | Document purpose/type based on content |
| Evidence checked | Sources or validators used |
| Findings | Finding IDs, or `None observed` only after review |
| Exclusion/block reason | Required for excluded or blocked items |
| Reviewer note | Limits, uncertainty, or follow-up |

## Controlled states

`DISCOVERED` → `QUEUED` → `IN_PROGRESS` → one terminal state:

- `INSPECTED`: required content review completed.
- `INSPECTED_WITH_LIMITATIONS`: reviewed, but a known limitation remains.
- `UNREADABLE`: could not be parsed/read.
- `BLOCKED`: access, tool, or safety restriction prevented review.
- `OUT_OF_SCOPE`: excluded by explicit scope rule, with reason.

Do not use `INSPECTED` for metadata-only listing. A file may have multiple validation dimensions; track their completion independently where needed.

## Completion rules

1. Reconcile discovered counts against the filesystem/tool inventory.
2. Account for every path, including hidden files where relevant and permitted.
3. Record generated, binary, vendor, build, cache, and archive exclusions explicitly; do not assume they are irrelevant.
4. A directory is not a substitute for individual file accounting.
5. Report both file count and bytes/size distribution where available.
6. Report coverage by directory, file type, and terminal status for large collections.
7. Any remaining nonterminal in-scope item makes the audit `PARTIAL`.
8. `UNREADABLE`, `BLOCKED`, and `INSPECTED_WITH_LIMITATIONS` remain visible in the final report and affect coverage interpretation.

## Suggested compact output

| Path | Type | Status | Depth | Evidence | Finding IDs | Limitation |
|---|---|---|---|---|---|---|

Include a machine-readable CSV/JSON export only when requested or supported by the environment.
