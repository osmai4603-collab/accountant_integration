# ARD-P7-01 — UFIS rule and mapping administration

## Delivered behavior

- `cmd/admin` registers the versioned UFIS routes and requires the P7 migration during startup/readiness.
- `POST /admin/v1/ufis/rules` and `/mappings` create inactive drafts; `GET` on either collection lists only global, caller-tenant, or caller-company-visible versions.
- `POST /admin/v1/ufis/{rules|mappings}/{id}/publish` requires `CONFIG_ADMIN`, a reason, a draft, and an approver different from the creator. Publication is transactional and activates the definition only after scope/window/database constraints pass.
- `POST .../{id}/retire` is an immediate retirement: it changes the lifecycle registry status and records the reason, including when its effective window starts in the future. Definition rows remain immutable; effective selectors exclude retired and superseded versions.
- `POST .../{id}/suspend` provides a temporary, audited emergency disable for a published version; `POST .../{id}/resume` restores that same immutable version after review. Both actions require a reason and a different actor from the draft creator.
- `POST .../{id}/supersede` creates a replacement draft linked to a published version. The original remains in force until the replacement is published; publication atomically deactivates and marks the old version superseded.
- `POST .../{id}/republish` copies an existing definition into a new draft with a caller-provided version and effective window. It never reactivates the historical row; publish the new draft separately.
- Scope shapes are `GLOBAL` (no tenant/company), `TENANT` (tenant only), and `COMPANY` (tenant and company). Tenant/company writes are checked against the authenticated principal. The database enforces valid effective windows, existing UFIS scope constraints, and no active overlap.
- Rules reject account references; mappings reject rule/recognition fields, matching the dictionary ownership boundaries.

## Immutability and evidence

The P7 migration registers every admin-managed record and adds database triggers that reject updates to published definition data and all deletes. Retirement, suspension, resumption, and supersession update only the lifecycle registry, never the published definition row. Effective selectors and overlap checks exclude suspended, retired, and superseded versions using that registry. Drafts are inserted inactive. Each create/publish/retire/suspend/resume/supersede action appends a row to `ufis_admin_version_events`; update/delete is rejected by a database trigger. Lifecycle metadata transitions are constrained and a deferred database trigger requires the matching append-only event before commit. The existing P4 `audit_records` hash chain remains append-only and receives request and completion records with actor, role, reason, and before/after state through the admin handler. A direct SQL update remains rejected even if a caller sets a custom session variable.

No update route exists for definitions. To correct or republish a record, create a new version. Historical derived events keep their originally pinned rule/mapping versions.

Operational semantics and API examples are documented in [ufis_admin_guide.md](../operations/ufis_admin_guide.md).

## Validation evidence

Focused Go and HTTP tests are in `internal/admin/ufis_test.go`; PostgreSQL lifecycle, self-approval, supersession, retirement, and direct-SQL immutability/audit checks are in `internal/persistence/postgres/ufis_admin_store_integration_test.go`. PostgreSQL tests require `INTEGRATION_DB_DSN` and create an isolated schema.
