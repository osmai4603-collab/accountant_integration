# Documentation Metrics Engine

## Purpose and rules

Metrics make observations reproducible; they do not replace expert judgment. For every metric report: name, definition, formula, numerator, denominator, raw counts, scope, exclusions, timestamp, source method, and limitations. Use `N/A` when a denominator is zero and `NOT MEASURED` when evidence is unavailable. Never silently treat unknown as zero.

## Core metrics

| Metric | Formula | Counting rule |
| --- | --- | --- |
| Inventory inspection coverage | inspected in-scope files / discovered in-scope files × 100 | Inspected means content was actually opened and reviewed to the declared depth; metadata-only is not inspected. |
| Content validation coverage | files with at least one applicable claim validated / files requiring claim validation × 100 | Report claim-level coverage as well if claim extraction is available. |
| Ownership coverage | active documents with evidenced owner / active documents × 100 | An owner inferred from a team name or commit author is not evidenced ownership. |
| Purpose coverage | documents with evidenced purpose and audience / documents assessed × 100 | Purpose and audience are separate fields; report each separately if possible. |
| Freshness coverage | active documents with a verified review/update signal within the policy window / active documents with an applicable freshness policy × 100 | If no review policy exists, report policy absence; do not invent a universal freshness window. |
| Broken internal link ratio | broken internal links / checked internal links × 100 | Distinguish missing target, malformed anchor, inaccessible target, and excluded dynamic link. |
| Orphan document ratio | eligible documents with no inbound internal links / eligible documents × 100 | Exclude intentional landing pages, private attachments, and externally indexed entry points with reasons. |
| Exact duplicate ratio | redundant exact-copy files beyond one canonical copy / eligible files × 100 | Use cryptographic hashes; do not count semantic overlap as exact duplicates. |
| Semantic overlap groups | count of evidence-supported overlap groups | Not a percentage unless a defensible denominator is defined. |
| Contradiction density | confirmed material contradictions / documents reviewed × 100 | Also report raw count and severity; avoid comparing unlike scopes. |

## Metric interpretation

- Always show raw counts beside percentages (for example, `18/24 = 75%`).
- Define exclusions before interpreting results.
- Compare only like-for-like scope, file types, and inspection depth.
- Do not aggregate unrelated dimensions into a single score by default.
- A metric can be high while quality is poor; explain what it does and does not measure.
- Report confidence and limitations separately from the metric value.

## Optional composite score

Only create a composite when the user requests it and approves weights. Publish dimensions, weights, normalization, missing-data treatment, and sensitivity. Do not let a strong score in one dimension hide a critical defect in another. Critical unresolved issues must be shown separately.

## Reproducibility record

Record: audit ID, date/time and timezone if available, repository revision/commit if available, scope expression, inventory method, supported file types, tool limitations, metric version, exclusions, and raw numerator/denominator values.
