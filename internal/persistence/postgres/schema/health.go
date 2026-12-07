package schema

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckIntegrationSchema verifies the integration tables used by P1-P13 services
// and returns a safe, non-DSN diagnostic when the schema is not installed.
func CheckIntegrationSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("postgres: integration pool is required")
	}
	var ready bool
	err := pool.QueryRow(ctx, `
		SELECT to_regclass(current_schema() || '.connected_systems') IS NOT NULL
		   AND to_regclass(current_schema() || '.inbox_events') IS NOT NULL
		   AND to_regclass(current_schema() || '.mapping_configs') IS NOT NULL
		   AND to_regclass(current_schema() || '.engine_submissions') IS NOT NULL
		   AND to_regclass(current_schema() || '.event_processing_attempts') IS NOT NULL
		   AND to_regclass(current_schema() || '.dead_letter_events') IS NOT NULL
		   AND to_regclass(current_schema() || '.outbox_messages') IS NOT NULL
		   AND to_regclass(current_schema() || '.reconciliation_runs') IS NOT NULL
		   AND to_regclass(current_schema() || '.reconciliation_items') IS NOT NULL
		   AND to_regclass(current_schema() || '.audit_records') IS NOT NULL
		   AND to_regclass(current_schema() || '.ufis_knowledge_releases') IS NOT NULL
		   AND to_regclass(current_schema() || '.ufis_financial_events_catalog') IS NOT NULL
		   AND to_regclass(current_schema() || '.ufis_financial_rules') IS NOT NULL
		   AND to_regclass(current_schema() || '.ufis_accounting_mappings') IS NOT NULL
		   AND to_regclass(current_schema() || '.derivation_decisions') IS NOT NULL
		   AND to_regclass(current_schema() || '.derived_financial_events') IS NOT NULL
		   AND to_regclass(current_schema() || '.derived_rule_evaluations') IS NOT NULL
		   AND to_regclass(current_schema() || '.posting_sets') IS NOT NULL
		   AND to_regclass(current_schema() || '.posting_set_members') IS NOT NULL
		   AND to_regclass(current_schema() || '.posting_set_attempts') IS NOT NULL
		   AND to_regclass(current_schema() || '.ufis_derivation_plans') IS NOT NULL
		   AND to_regclass(current_schema() || '.ufis_admin_versions') IS NOT NULL
		   AND to_regclass(current_schema() || '.ufis_admin_version_events') IS NOT NULL
		   AND to_regclass(current_schema() || '.connector_checkpoints') IS NOT NULL
		   AND to_regclass(current_schema() || '.connector_file_imports') IS NOT NULL
		   AND to_regclass(current_schema() || '.connector_oauth_tokens') IS NOT NULL
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='inbox_events'
			  AND column_name='raw_payload_bytes'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='inbox_events'
			  AND column_name='retry_attempt'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='posting_sets'
			  AND column_name='fencing_token'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='outbox_messages'
			  AND column_name='fencing_token'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='reconciliation_items'
			  AND column_name='posting_disposition'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='connected_systems'
			  AND column_name='allowed_ledger_ids'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='connected_systems'
			  AND column_name='previous_secret_ref'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='outbox_messages'
			  AND column_name='traceparent'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='connector_checkpoints'
			  AND column_name='pull_lease_owner'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='connector_checkpoints'
			  AND column_name='pull_lease_until'
		   )
		   AND EXISTS (
			SELECT 1 FROM pg_constraint
			WHERE conrelid = (current_schema() || '.outbox_messages')::regclass
			  AND conname = 'outbox_messages_status_check'
			  AND pg_get_constraintdef(oid) LIKE '%DEAD_LETTER%'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='inbox_events'
			  AND column_name='convoy_bypassed_at'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='engine_submissions'
			  AND column_name='failure_code'
		   )
		   AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name='engine_submissions'
			  AND column_name='failure_message'
		   )`).Scan(&ready)
	if err != nil {
		return fmt.Errorf("postgres: inspect integration schema: %w", err)
	}
	if !ready {
		return errors.New("postgres: integration schema is missing; apply migrations/000001_init_integration_core.up.sql through migrations/000017_outbox_fencing_token.up.sql")
	}
	return nil
}
