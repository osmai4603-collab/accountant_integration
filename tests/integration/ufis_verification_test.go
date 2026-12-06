package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/derivation"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
	"github.com/osmai4603-collab/accountant_integration/internal/orchestration"
	orchestrationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"
	"github.com/osmai4603-collab/accountant_integration/internal/routing"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
	"github.com/osmai4603-collab/accountant_integration/tests/testsupport"
	"github.com/shopspring/decimal"
)

func insertUfisRelease(t *testing.T, ctx context.Context, fixture *testsupport.SaleFixture, code string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := fixture.Integration.Exec(ctx, `
		INSERT INTO ufis_knowledge_releases (
			id,release_code,event_dictionary_version,data_dictionary_version,
			financial_rules_version,accounting_mapping_version,contract_schema_version,
			scope_type,tenant_id,company_id,effective_from,created_by,approved_by
		) VALUES ($1,$2,'ed-p8','dd-p8','fr-p8','am-p8','cs-p8',
			'COMPANY',$3,$4,$5,'p8-test','p8-test')`,
		id, code, fixture.TenantID, fixture.CompanyID, fixture.EffectiveAt)
	if err != nil {
		t.Fatalf("insert UFIS release: %v", err)
	}
	return id
}

func insertUfisPlan(t *testing.T, ctx context.Context, fixture *testsupport.SaleFixture, releaseID uuid.UUID, eventType string, specs []derivation.DerivativeSpec) {
	t.Helper()
	raw, err := json.Marshal(specs)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("[]")
	}
	policy := "INDEPENDENT"
	if len(specs) == 0 {
		policy = "INDEPENDENT"
	}
	_, err = fixture.Integration.Exec(ctx, `
		INSERT INTO ufis_derivation_plans (
			id,operational_event_type,scope_type,tenant_id,company_id,
			rule_id,rule_version,reason_code,knowledge_release_id,
			posting_policy,derivative_specs,effective_from,is_active
		) VALUES ($1,$2,'COMPANY',$3,$4,'P8-RULE','1','P8_RECOGNITION',$5,$6,$7::jsonb,$8,TRUE)`,
		uuid.New(), eventType, fixture.TenantID, fixture.CompanyID, releaseID, policy, string(raw), fixture.EffectiveAt)
	if err != nil {
		t.Fatalf("insert UFIS derivation plan: %v", err)
	}
}

func insertUfisRuleAndMappings(t *testing.T, ctx context.Context, fixture *testsupport.SaleFixture, releaseID uuid.UUID, eventCodes []string) {
	t.Helper()
	seen := make(map[string]struct{})
	for _, code := range eventCodes {
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		_, err := fixture.Integration.Exec(ctx, `
			INSERT INTO ufis_financial_rules (
				id,rule_id,version,name_ar,description,event_code,eligibility_predicate,
				recognition_basis,measurement_basis,reason_code,outcome,reversal_policy,
				scope_type,tenant_id,company_id,knowledge_release_id,effective_from,created_by
			) VALUES ($1,'P8-RULE','1',$2,'P8 verification rule',$2,'{}'::jsonb,
				'IFRS_15','TRANSACTION_AMOUNT','P8_RECOGNITION','SINGLE_DERIVATION','NONE',
				'COMPANY',$3,$4,$5,$6,'p8-test')`,
			uuid.New(), code, fixture.TenantID, fixture.CompanyID, releaseID, fixture.EffectiveAt)
		if err != nil {
			t.Fatalf("insert UFIS rule %s: %v", code, err)
		}
		template, err := json.Marshal(map[string]any{
			"journal_id":        fixture.JournalID,
			"debit_account_id":  fixture.CashAccountID,
			"credit_account_id": fixture.RevenueID,
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = fixture.Integration.Exec(ctx, `
			INSERT INTO ufis_accounting_mappings (
				id,mapping_id,version,financial_event_code,name_ar,description,journal_template,
				functional_currency,scope_type,tenant_id,company_id,knowledge_release_id,effective_from,is_active,created_by
			) VALUES ($1,$2,'1',$3,$3,'P8 verification mapping',$4::jsonb,
				'SAR','COMPANY',$5,$6,$7,$8,TRUE,'p8-test')`,
			uuid.New(), "P8-MAP-"+code, code, string(template),
			fixture.TenantID, fixture.CompanyID, releaseID, fixture.EffectiveAt)
		if err != nil {
			t.Fatalf("insert UFIS mapping %s: %v", code, err)
		}
	}
}

func insertUfisSingleRuleAndMapping(t *testing.T, ctx context.Context, fixture *testsupport.SaleFixture, releaseID uuid.UUID, code string, template map[string]any) {
	t.Helper()
	_, err := fixture.Integration.Exec(ctx, `
			INSERT INTO ufis_financial_rules (
				id,rule_id,version,name_ar,description,event_code,eligibility_predicate,
				recognition_basis,measurement_basis,reason_code,outcome,reversal_policy,
				scope_type,tenant_id,company_id,knowledge_release_id,effective_from,created_by
			) VALUES ($1,'P8-RULE','1',$2,'P8 verification rule',$2,'{}'::jsonb,
				'IFRS_15','TRANSACTION_AMOUNT','P8_RECOGNITION','SINGLE_DERIVATION','NONE',
				'COMPANY',$3,$4,$5,$6,'p8-test')`,
		uuid.New(), code, fixture.TenantID, fixture.CompanyID, releaseID, fixture.EffectiveAt)
	if err != nil {
		t.Fatalf("insert UFIS rule %s: %v", code, err)
	}
	raw, err := json.Marshal(template)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fixture.Integration.Exec(ctx, `
			INSERT INTO ufis_accounting_mappings (
				id,mapping_id,version,financial_event_code,name_ar,description,journal_template,
				functional_currency,scope_type,tenant_id,company_id,knowledge_release_id,effective_from,is_active,created_by
			) VALUES ($1,$2,'1',$3,$3,'P8 verification mapping',$4::jsonb,
				'SAR','COMPANY',$5,$6,$7,$8,TRUE,'p8-test')`,
		uuid.New(), "P8-MAP-"+code, code, string(raw),
		fixture.TenantID, fixture.CompanyID, releaseID, fixture.EffectiveAt)
	if err != nil {
		t.Fatalf("insert UFIS mapping %s: %v", code, err)
	}
}

type failThirdDraftGateway struct {
	delegate    port.EngineGateway
	submitCalls int
	failCalls   int
}

func (g *failThirdDraftGateway) Submit(ctx context.Context, command port.EngineCommand) (port.EngineResult, error) {
	g.submitCalls++
	if g.submitCalls == 3 {
		g.failCalls++
		return port.EngineResult{Status: port.StatusEngineRejected, FailureCode: "P8_TEMPORARY_PARTIAL_FAILURE"}, nil
	}
	return g.delegate.Submit(ctx, command)
}

func (g *failThirdDraftGateway) GetStatus(ctx context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (port.EngineResult, error) {
	return g.delegate.GetStatus(ctx, companyID, sourceSystem, idempotencyKey)
}

func (g *failThirdDraftGateway) HealthCheck(ctx context.Context) error {
	return g.delegate.HealthCheck(ctx)
}

func buildUFISProcessor(t *testing.T, fixture *testsupport.SaleFixture, runtime *testsupport.Runtime, overrides ...port.EngineGateway) *orchestration.Processor {
	t.Helper()
	engine := runtime.Gateway
	if len(overrides) > 0 && overrides[0] != nil {
		engine = overrides[0]
	}
	planStore, err := orchestrationpostgres.NewDerivationPlanStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	planner, err := derivation.NewPlanner(planStore)
	if err != nil {
		t.Fatal(err)
	}
	derivationStore, err := orchestrationpostgres.NewDerivationStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	rulesStore, err := orchestrationpostgres.NewRulesStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	evaluator, err := rules.NewEvaluator(rulesStore)
	if err != nil {
		t.Fatal(err)
	}
	postingStore, err := orchestrationpostgres.NewPostingSetStore(fixture.Integration)
	if err != nil {
		t.Fatal(err)
	}
	resolver := runtime.Identity
	ufis, err := orchestration.NewUFISProcessor(
		runtime.Lifecycle,
		runtime.Normalizer,
		runtime.Validator,
		resolver,
		routing.NewSelector(),
		planner,
		derivation.NewService(),
		derivationStore,
		evaluator,
		rulesStore,
		runtime.Mapper,
		postingStore,
		engine,
		runtime.Gateway.(port.ReversalGateway),
		orchestration.UFISProcessorOptions{EngineTimeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	processor, err := orchestration.NewProcessor(
		runtime.Lifecycle,
		runtime.Normalizer,
		runtime.Validator,
		resolver,
		routing.NewSelector(),
		runtime.Mapper,
		engine,
		orchestration.ProcessorOptions{
			WorkerID:       "p8-verification-worker",
			UFISProcessor:  ufis,
			UFISEventTypes: []string{"commerce.sale.completed"},
		})
	if err != nil {
		t.Fatal(err)
	}
	return processor
}

func TestP8UFISLiveVerificationZeroAndMany(t *testing.T) {
	ctx := context.Background()

	t.Run("one_financial_event", func(t *testing.T) {
		fixture := testsupport.NewSaleFixture(t)
		runtime := fixture.NewRuntime(t)
		releaseID := insertUfisRelease(t, ctx, fixture, "P8-ONE")
		code := "P8_ONE_FINANCIAL_EVENT"
		amount, err := contracts.NewMoney(decimal.NewFromInt(115), "SAR")
		if err != nil {
			t.Fatal(err)
		}
		spec := derivation.DerivativeSpec{
			FinancialEventCode:    code,
			SourceLineKey:         "line-1",
			SemanticTargetKey:     "P8-REVENUE",
			BusinessDiscriminator: "p8-one",
			Amount:                amount,
			PostingPolicy:         "INDEPENDENT",
		}
		insertUfisPlan(t, ctx, fixture, releaseID, "commerce.sale.completed", []derivation.DerivativeSpec{spec})
		insertUfisSingleRuleAndMapping(t, ctx, fixture, releaseID, code, map[string]any{
			"journal_id":        fixture.JournalID,
			"debit_account_id":  fixture.CashAccountID,
			"credit_account_id": fixture.RevenueID,
		})
		accepted, err := fixture.AcceptSale(ctx, fixture.NewSaleBody(t, "p8-one", "p8-one-sale", "115.00", fixture.CompanyID), "p8-one")
		if err != nil {
			t.Fatalf("accept one-sale: %v", err)
		}
		processor := buildUFISProcessor(t, fixture, runtime)
		for i := range 10 {
			worked, err := processor.ProcessOne(ctx)
			if err != nil {
				t.Fatalf("process one-sale pass %d: %v", i+1, err)
			}
			if !worked {
				break
			}
		}
		var children, postedMembers int
		if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM derived_financial_events WHERE parent_event_id=$1`, accepted.EventID).Scan(&children); err != nil {
			t.Fatal(err)
		}
		if err := fixture.Integration.QueryRow(ctx, `
			SELECT count(*) FROM posting_set_members m JOIN derived_financial_events d ON d.derived_event_id=m.derived_event_id
			WHERE d.parent_event_id=$1 AND m.status='POSTED'`, accepted.EventID).Scan(&postedMembers); err != nil {
			t.Fatal(err)
		}
		if children != 1 || postedMembers != 1 {
			t.Fatalf("one-event evidence: children=%d posted_members=%d, want 1/1", children, postedMembers)
		}
	})

	t.Run("zero_financial_impact", func(t *testing.T) {
		fixture := testsupport.NewSaleFixture(t)
		runtime := fixture.NewRuntime(t)
		releaseID := insertUfisRelease(t, ctx, fixture, "P8-ZERO")
		insertUfisPlan(t, ctx, fixture, releaseID, "commerce.sale.completed", nil)
		body := fixture.NewSaleBody(t, "p8-zero", "p8-zero-sale", "115.00", fixture.CompanyID)
		accepted, err := fixture.AcceptSale(ctx, body, "p8-zero")
		if err != nil {
			t.Fatalf("accept zero-impact sale: %v", err)
		}
		processor := buildUFISProcessor(t, fixture, runtime)
		if worked, err := processor.ProcessOne(ctx); err != nil || !worked {
			t.Fatalf("process zero-impact event: worked=%v err=%v", worked, err)
		}
		var status string
		if err := fixture.Integration.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != "NO_FINANCIAL_IMPACT" {
			t.Fatalf("zero-impact status = %s, want NO_FINANCIAL_IMPACT", status)
		}
		var decisions int
		if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM derivation_decisions WHERE parent_event_id=$1 AND outcome='NO_FINANCIAL_IMPACT'`, accepted.EventID).Scan(&decisions); err != nil {
			t.Fatal(err)
		}
		if decisions != 1 {
			t.Fatalf("zero-impact evidence decisions = %d, want 1", decisions)
		}
	})

	t.Run("independent_partial_replay", func(t *testing.T) {
		fixture := testsupport.NewSaleFixture(t)
		runtime := fixture.NewRuntime(t)
		releaseID := insertUfisRelease(t, ctx, fixture, "P8-PARTIAL")
		code := "P8_PARTIAL_FINANCIAL_EVENT"
		amount, err := contracts.NewMoney(decimal.NewFromInt(115), "SAR")
		if err != nil {
			t.Fatal(err)
		}
		spec := derivation.DerivativeSpec{
			FinancialEventCode:    code,
			SourceLineKey:         "line-1",
			SemanticTargetKey:     "P8-PARTIAL",
			BusinessDiscriminator: "p8-partial",
			Amount:                amount,
			PostingPolicy:         "INDEPENDENT",
		}
		insertUfisPlan(t, ctx, fixture, releaseID, "commerce.sale.completed", []derivation.DerivativeSpec{spec})
		parts := make([]map[string]any, 5)
		for i := range parts {
			debit := fixture.CashAccountID
			if i == 2 {
				debit = uuid.New()
			}
			parts[i] = map[string]any{
				"key":               fmt.Sprintf("draft-%d", i+1),
				"debit_account_id":  debit,
				"credit_account_id": fixture.RevenueID,
				"amount_ratio":      "0.20",
			}
		}
		insertUfisSingleRuleAndMapping(t, ctx, fixture, releaseID, code, map[string]any{
			"journal_id":     fixture.JournalID,
			"journal_drafts": parts,
		})
		accepted, err := fixture.AcceptSale(ctx, fixture.NewSaleBody(t, "p8-partial", "p8-partial-sale", "115.00", fixture.CompanyID), "p8-partial")
		if err != nil {
			t.Fatalf("accept partial-sale: %v", err)
		}
		processor := buildUFISProcessor(t, fixture, runtime, &failThirdDraftGateway{delegate: runtime.Gateway})
		for i := 0; i < 10; i++ {
			worked, err := processor.ProcessOne(ctx)
			if err != nil {
				t.Fatalf("process partial-sale pass %d: %v", i+1, err)
			}
			if !worked {
				break
			}
		}
		var posted, failed int
		var parentStatus string
		if err := fixture.Integration.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE m.status='POSTED'),
			       count(*) FILTER (WHERE m.status='FAILED')
			FROM posting_set_members m JOIN derived_financial_events d ON d.derived_event_id=m.derived_event_id
			WHERE d.parent_event_id=$1`, accepted.EventID).Scan(&posted, &failed); err != nil {
			t.Fatal(err)
		}
		if err := fixture.Integration.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&parentStatus); err != nil {
			t.Fatal(err)
		}
		var reconciliationRequired int
		if err := fixture.Integration.QueryRow(ctx, `
			SELECT count(*) FROM posting_set_members m
			JOIN derived_financial_events d ON d.derived_event_id=m.derived_event_id
			WHERE d.parent_event_id=$1 AND m.status='RECONCILIATION_REQUIRED'`, accepted.EventID).Scan(&reconciliationRequired); err != nil {
			t.Fatal(err)
		}
		if reconciliationRequired != 1 || parentStatus != "RECONCILIATION_REQUIRED" {
			rows, _ := fixture.Integration.Query(ctx, `
				SELECT m.status,m.command_key,m.engine_entry_id
				FROM posting_set_members m JOIN derived_financial_events d ON d.derived_event_id=m.derived_event_id
				WHERE d.parent_event_id=$1`, accepted.EventID)
			var details string
			if rows != nil {
				defer rows.Close()
				for rows.Next() {
					var status, key, entry string
					_ = rows.Scan(&status, &key, &entry)
					details += fmt.Sprintf("[%s,%s,%s] ", status, key, entry)
				}
			}
			t.Fatalf("unknown-outcome replay evidence: posted=%d failed=%d reconciliation=%d parent=%s, want 1/RECONCILIATION_REQUIRED details=%s", posted, failed, reconciliationRequired, parentStatus, details)
		}

		for i := 0; i < 5; i++ {
			worked, err := processor.ProcessOne(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !worked {
				break
			}
		}
		var replayPosted, replayFailed, replaySets int
		if err := fixture.Integration.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE m.status='POSTED'),
			       count(*) FILTER (WHERE m.status='FAILED')
			FROM posting_set_members m JOIN derived_financial_events d ON d.derived_event_id=m.derived_event_id
			WHERE d.parent_event_id=$1`, accepted.EventID).Scan(&replayPosted, &replayFailed); err != nil {
			t.Fatal(err)
		}
		if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM posting_sets WHERE parent_event_id=$1`, accepted.EventID).Scan(&replaySets); err != nil {
			t.Fatal(err)
		}
		if replayPosted != posted || replayFailed != failed || replaySets != 1 {
			t.Fatalf("partial replay changed evidence: posted=%d/%d failed=%d/%d sets=%d", replayPosted, posted, replayFailed, failed, replaySets)
		}
	})

	t.Run("many_financial_events", func(t *testing.T) {
		fixture := testsupport.NewSaleFixture(t)
		runtime := fixture.NewRuntime(t)
		releaseID := insertUfisRelease(t, ctx, fixture, "P8-MANY")
		specs := make([]derivation.DerivativeSpec, 5)
		codes := make([]string, 5)
		for i := range specs {
			codes[i] = "P8_FINANCIAL_EVENT"
			amount, err := contracts.NewMoney(decimal.NewFromInt(23), "SAR")
			if err != nil {
				t.Fatal(err)
			}
			specs[i] = derivation.DerivativeSpec{
				FinancialEventCode: codes[i], SourceLineKey: fmt.Sprintf("line-%d", i+1),
				SemanticTargetKey: "P8-REVENUE", BusinessDiscriminator: fmt.Sprintf("p8-%d", i+1),
				Amount:        amount,
				PostingPolicy: "INDEPENDENT",
			}
		}
		insertUfisPlan(t, ctx, fixture, releaseID, "commerce.sale.completed", specs)
		insertUfisRuleAndMappings(t, ctx, fixture, releaseID, codes)
		body := fixture.NewSaleBody(t, "p8-many", "p8-many-sale", "115.00", fixture.CompanyID)
		accepted, err := fixture.AcceptSale(ctx, body, "p8-many")
		if err != nil {
			t.Fatalf("accept many-sale: %v", err)
		}
		processor := buildUFISProcessor(t, fixture, runtime)
		for i := 0; i < 10; i++ {
			worked, err := processor.ProcessOne(ctx)
			if err != nil {
				t.Fatalf("process many-sale pass %d: %v", i+1, err)
			}
			if !worked {
				break
			}
		}

		var children, postedMembers int
		if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM derived_financial_events WHERE parent_event_id=$1`, accepted.EventID).Scan(&children); err != nil {
			t.Fatal(err)
		}
		if err := fixture.Integration.QueryRow(ctx, `
			SELECT count(*) FROM posting_set_members m
			JOIN derived_financial_events d ON d.derived_event_id=m.derived_event_id
			WHERE d.parent_event_id=$1 AND m.status='POSTED'`, accepted.EventID).Scan(&postedMembers); err != nil {
			t.Fatal(err)
		}
		if children != 5 || postedMembers != 5 {
			var parentStatus string
			var failureCode, failureDetail string
			var ruleCount, postingSetCount int
			_ = fixture.Integration.QueryRow(ctx, `SELECT status FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&parentStatus)
			_ = fixture.Integration.QueryRow(ctx, `SELECT COALESCE(failure_code,''),COALESCE(failure_detail,'') FROM inbox_events WHERE event_id=$1`, accepted.EventID).Scan(&failureCode, &failureDetail)
			var dlqCode, dlqMessage string
			_ = fixture.Integration.QueryRow(ctx, `SELECT COALESCE(failure_code,''),COALESCE(failure_message,'') FROM dead_letter_events WHERE event_id=$1 ORDER BY created_at DESC LIMIT 1`, accepted.EventID).Scan(&dlqCode, &dlqMessage)
			failureCode = dlqCode
			failureDetail = dlqMessage
			_ = fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM derived_rule_evaluations e JOIN derived_financial_events d ON d.derived_event_id=e.derived_event_id WHERE d.parent_event_id=$1`, accepted.EventID).Scan(&ruleCount)
			_ = fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM posting_sets WHERE parent_event_id=$1`, accepted.EventID).Scan(&postingSetCount)
			rows, _ := fixture.Integration.Query(ctx, `
				SELECT d.derived_status,m.status,m.command_key,m.engine_entry_id
				FROM derived_financial_events d
				LEFT JOIN posting_set_members m ON m.derived_event_id=d.derived_event_id
				WHERE d.parent_event_id=$1`, accepted.EventID)
			var details string
			if rows != nil {
				defer rows.Close()
				for rows.Next() {
					var childStatus, memberStatus, commandKey, engineEntry string
					_ = rows.Scan(&childStatus, &memberStatus, &commandKey, &engineEntry)
					details += fmt.Sprintf("[%s,%s,%s,%s] ", childStatus, memberStatus, commandKey, engineEntry)
				}
			}
			t.Fatalf("N-event evidence: children=%d posted_members=%d parent=%s failure=%s/%s rule_evaluations=%d posting_sets=%d want 5/5 details=%s", children, postedMembers, parentStatus, failureCode, failureDetail, ruleCount, postingSetCount, details)
		}

		// Replay must not create another derivation or another posting set.
		worked, err := processor.ProcessOne(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if worked {
			t.Log("claim loop found additional work during replay; status remains checked below")
		}
		var replayChildren, postingSets int
		if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM derived_financial_events WHERE parent_event_id=$1`, accepted.EventID).Scan(&replayChildren); err != nil {
			t.Fatal(err)
		}
		if err := fixture.Integration.QueryRow(ctx, `SELECT count(*) FROM posting_sets WHERE parent_event_id=$1`, accepted.EventID).Scan(&postingSets); err != nil {
			t.Fatal(err)
		}
		if replayChildren != 5 || postingSets != 1 {
			t.Fatalf("historical replay duplication: children=%d posting_sets=%d", replayChildren, postingSets)
		}

		newReleaseID := uuid.New()
		_, err = fixture.Integration.Exec(ctx, `
			INSERT INTO ufis_knowledge_releases (
				id,release_code,event_dictionary_version,data_dictionary_version,
				financial_rules_version,accounting_mapping_version,contract_schema_version,
				scope_type,effective_from,created_by,approved_by
			) VALUES ($1,'P8-HISTORICAL-NEW','ed-p8-new','dd-p8-new','fr-p8-new','am-p8-new','cs-p8-new',
				'GLOBAL',$2,'p8-test','p8-test')`,
			newReleaseID, fixture.EffectiveAt)
		if err != nil {
			t.Fatalf("insert new historical release: %v", err)
		}
		var originalRelease string
		if err := fixture.Integration.QueryRow(ctx, `
			SELECT knowledge_release_id::text FROM derived_financial_events
			WHERE parent_event_id=$1 LIMIT 1`, accepted.EventID).Scan(&originalRelease); err != nil {
			t.Fatal(err)
		}
		if originalRelease != releaseID.String() {
			t.Fatalf("historical child release = %s, want original %s", originalRelease, releaseID)
		}
	})
}
