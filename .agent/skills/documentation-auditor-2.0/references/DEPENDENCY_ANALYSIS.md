# Documentation Dependency Analysis Protocol

## Graph model

Represent documents/resources as nodes and references as directed edges. Record edge type where possible:

- internal hyperlink or relative path;
- heading/anchor link;
- embedded image, diagram, or downloadable asset;
- include/import/transclusion;
- named authoritative reference;
- external URL;
- generated navigation/index entry.

For each edge capture source, target, type, validation status, and evidence/location.

## Required checks

1. Broken targets: missing files, invalid anchors, inaccessible resources, malformed paths.
2. Inbound references: what points to each document.
3. Outbound references: what each document depends on.
4. Orphans: eligible documents with no inbound references.
5. Cycles: circular navigation or include dependencies; distinguish harmless cross-link cycles from build-breaking include cycles.
6. High fan-in: heavily referenced documents whose change has broad impact.
7. Authority dependencies: documents that rely on policies, standards, decisions, or schemas as sources of truth.
8. External references: reachable only if tools/network access permit; otherwise mark `NOT CHECKED`, not broken.

## Change-impact protocol

Before recommending or applying a move, rename, merge, split, archive, or deletion:

- enumerate inbound and outbound references;
- locate links in navigation, indexes, configuration, templates, and generated manifests;
- search for literal path mentions and identifiers, not just hyperlinks;
- identify external consumers when evidence is available;
- propose redirects, compatibility aliases, or replacement links where appropriate;
- revalidate all affected edges after authorized changes.

## Output

Maintain a dependency register with source, target, reference type, status, impact, and proposed action. For high fan-in nodes, report inbound reference count and representative dependents. Never infer that a document is unused solely because it has no inbound Markdown link; it may be linked externally or consumed by tooling.
