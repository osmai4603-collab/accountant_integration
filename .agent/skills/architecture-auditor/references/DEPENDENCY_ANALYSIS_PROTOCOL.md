# Dependency Analysis Protocol

## 1. Graph contract

Before collecting edges, state:

- **Graph level:** workspace, project, package/module, component, service, deployment unit, or a deliberately separate graph for each level.
- **Node identity:** how a component is uniquely identified and how generated/vendor/test components are treated.
- **Direction:** use `consumer -> dependency` consistently.
- **Edge semantics:** import/reference, call, DI registration, runtime invocation, event subscription/publication, shared data, file, network/API, or deployment dependency. Do not mix edge types without labeling them.
- **Reachability:** direct edges by default; label transitive closure separately.

## 2. Discovery sequence

1. Read workspace, project, package, and dependency manifests.
2. Identify module/package boundaries, build targets, source roots, and composition roots.
3. Collect static import/reference edges with ecosystem tools or bounded manual inspection.
4. Separately inspect DI, reflection, plugins, generated registration, configuration-driven loading, RPC/HTTP, events/queues, shared databases, files, and deployment dependencies.
5. Detect cycles and strongly connected components for each declared graph/edge type.
6. Identify high fan-in/fan-out nodes, cross-boundary edges, dependencies on volatile details, and shared ownership assumptions.
7. Trace representative critical paths end-to-end, from entry point through policy/logic to external effects or persistence.
8. Compare observed edges with documented ownership, intended boundaries, and quality-attribute needs.
9. Record exclusions, unresolved dynamic edges, tool limitations, and confidence.

## 3. Example tools

- Go: `go list`, `go mod graph`
- Java: `jdeps`, ArchUnit
- Python: `import-linter`, `pydeps`
- TypeScript/JavaScript: `dependency-cruiser`, `madge`
- .NET: NDepend, NetArchTest

Examples are not mandatory requirements. Inspect tool configuration and side effects before running tools; see `SAFE_EXECUTION_PROTOCOL.md`. Verify tool output against source. A tool's inability to detect a dynamic edge does not prove that the edge is absent.

## 4. Dependency finding evidence schema

A dependency-related finding must identify:

- consumer and dependency (both endpoints);
- graph level, direction, edge type, and direct/transitive status;
- exact evidence (file, symbol, registration, route, schema, or configuration);
- intended ownership/boundary and where the edge crosses it;
- credible change, build, test, security, or failure consequence;
- counter-evidence and legitimate design intent considered;
- unresolved dynamic edges, exclusions, and limitations;
- proportionate remediation and verification criteria.

## 5. False-positive controls

Before reporting a missing or forbidden dependency, check generated registration, reflection, runtime composition, feature flags, plugin discovery, dependency injection, code generation, configuration, tests, and startup/bootstrap paths. Distinguish compile-time dependency from runtime communication and shared-data coupling. Avoid treating every cross-layer reference or central module as a defect without a demonstrated consequence.
