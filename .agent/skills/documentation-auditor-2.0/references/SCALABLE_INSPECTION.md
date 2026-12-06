# Scalable Repository Inspection Strategy

## Inventory-first workflow

1. Inventory before reading; capture paths, formats, sizes, timestamps, and hashes where supported.
2. Exclude only with a documented rule; retain excluded items in the coverage register.
3. Prioritize normative, high-impact, frequently referenced, recently changed, and user-identified documents.
4. Process in bounded batches; persist stable progress in the coverage matrix.
5. Read complete content for high-risk and authoritative documents. For very large documents, use structured section-level passes and mark depth/limitations.
6. Use sampling only for explicitly low-risk homogeneous collections; disclose sample design, sample size, and confidence limitations. Sampling cannot support a claim that every file was inspected.
7. Resume from recorded states; do not silently restart or count prior metadata scans as content review.

## File handling

- Use format-appropriate parsers when available.
- Report unsupported, encrypted, corrupted, binary, generated, or oversized files.
- Avoid executing repository content or macros to inspect documentation.
- Treat generated output and source templates as separate evidence when both matter.
- Avoid repeatedly reading duplicate byte-identical content; still record every duplicate path and verify whether path-specific context differs.

## Prioritization

Prioritize by authority, user impact, risk, dependency fan-in, change recency, and uncertainty. Do not let file size or directory order determine importance.

## Resource limits

Record tool/context limits, batch size, truncation, parser errors, and any sections not read. Do not imply full-content inspection when only excerpts were inspected. Use a staged report if necessary and label it `PARTIAL` until the completion gate passes.
