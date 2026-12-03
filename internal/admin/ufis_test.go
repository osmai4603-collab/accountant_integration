package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

type fakeUFISStore struct {
	versions        []UFISVersion
	createErr       error
	transitionErr   error
	createCalls     int
	transitionCalls int
	lastAction      string
	lastSupersedes  *uuid.UUID
}

func (s *fakeUFISStore) CreateDraft(_ context.Context, kind UFISKind, definition json.RawMessage, actor, role, reason string, supersedes *uuid.UUID) (UFISVersion, error) {
	s.createCalls++
	s.lastSupersedes = supersedes
	if s.createErr != nil {
		return UFISVersion{}, s.createErr
	}
	version := UFISVersion{Kind: kind, ID: uuid.New(), Status: "DRAFT", CreatedBy: actor,
		CreatedRole: role, Reason: reason, Definition: definition, CreatedAt: time.Now().UTC()}
	s.versions = append(s.versions, version)
	return version, nil
}

func (s *fakeUFISStore) ListVersions(context.Context, string, []uuid.UUID, UFISKind) ([]UFISVersion, error) {
	return s.versions, nil
}

func (s *fakeUFISStore) GetVersion(_ context.Context, _ string, _ []uuid.UUID, kind UFISKind, id uuid.UUID) (UFISVersion, error) {
	for _, version := range s.versions {
		if version.Kind == kind && version.ID == id {
			return version, nil
		}
	}
	return UFISVersion{}, ErrUFISVersionNotFound
}

func (s *fakeUFISStore) Transition(_ context.Context, _ string, _ []uuid.UUID, kind UFISKind, id uuid.UUID, action, actor, role, reason string) (UFISVersion, error) {
	s.transitionCalls++
	s.lastAction = action
	if s.transitionErr != nil {
		return UFISVersion{}, s.transitionErr
	}
	for _, version := range s.versions {
		if version.Kind == kind && version.ID == id && version.Status == "DRAFT" && action == "PUBLISH" && version.CreatedBy == actor {
			return UFISVersion{}, ErrUFISStateConflict
		}
	}
	return UFISVersion{Status: action, CreatedBy: actor, CreatedRole: role, Reason: reason}, nil
}

func TestUFISEmergencySuspendRouteRequiresAuditAndReason(t *testing.T) {
	company, versionID := uuid.New(), uuid.New()
	store := &fakeUFISStore{versions: []UFISVersion{{
		Kind: UFISMapping, ID: versionID, Status: "PUBLISHED", CreatedBy: "creator",
	}}}
	handler, audit, secret := makeUFISHandler(t, company, store)
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/ufis/mappings/"+versionID.String()+"/suspend?company_id="+company.String(),
		strings.NewReader(`{"reason":"emergency review"}`))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || store.lastAction != "SUSPEND" || len(audit.records) != 2 ||
		audit.records[0].Action != "UFIS_VERSION_SUSPENDED" || audit.records[1].Action != "UFIS_VERSION_SUSPENDED_COMPLETED" {
		t.Fatalf("suspend status=%d action=%q audit=%#v body=%s", response.Code, store.lastAction, audit.records, response.Body.String())
	}
}

func makeUFISHandler(t *testing.T, company uuid.UUID, store *fakeUFISStore) (*Handler, *fakeAuditStore, []byte) {
	t.Helper()
	secret := []byte("01234567890123456789012345678901")
	verifier, err := security.NewVerifier(secret)
	if err != nil {
		t.Fatal(err)
	}
	audit := &fakeAuditStore{}
	handler, err := NewHandler(Dependencies{
		Events: &fakeEventStore{}, Replay: &fakeReplayRunner{}, Reconciliation: fakeReconciliationRunner{},
		Discrepancies: &fakeDiscrepancyResolver{}, UFIS: store, Audit: audit, Verifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	return handler, audit, secret
}

func TestUFISDefinitionValidatesWindowAndScopeShape(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	body := `{"rule_id":"sale","version":"2","name_ar":"قاعدة","description":"sale","event_code":"SALE_REVENUE","eligibility_predicate":{},"recognition_basis":"IFRS_15","measurement_basis":"TRANSACTION_AMOUNT","reason_code":"SALE","outcome":"SINGLE_DERIVATION","reversal_policy":"NONE","scope":{"scope_type":"COMPANY","tenant_id":"tenant-a","company_id":"` + uuid.NewString() + `"},"effective_from":"` + from.Format(time.RFC3339) + `","effective_to":"` + to.Format(time.RFC3339) + `"}`
	if err := ValidateUFISDefinition(UFISRule, json.RawMessage(body)); err != nil {
		t.Fatalf("valid rule rejected: %v", err)
	}
	invalidWindow := strings.Replace(body, to.Format(time.RFC3339), from.Format(time.RFC3339), 1)
	if err := ValidateUFISDefinition(UFISRule, json.RawMessage(invalidWindow)); !errors.Is(err, ErrInvalidUFISDefinition) {
		t.Fatalf("non-increasing effective window error = %v", err)
	}
	invalidScope := strings.Replace(body, `"company_id":"`, `"company_id":null,"tenant_id":"`, 1)
	if err := ValidateUFISDefinition(UFISRule, json.RawMessage(invalidScope)); !errors.Is(err, ErrInvalidUFISDefinition) {
		t.Fatalf("invalid scope shape error = %v", err)
	}
}

func TestUFISDraftRequiresConfigAdminAndIsAudited(t *testing.T) {
	company := uuid.New()
	store := &fakeUFISStore{}
	handler, audit, secret := makeUFISHandler(t, company, store)
	mux := http.NewServeMux()
	handler.Register(mux)
	body := `{"reason":"initial approved configuration","definition":{"rule_id":"sale","version":"1","name_ar":"sale","description":"sale","event_code":"SALE_REVENUE","eligibility_predicate":{},"recognition_basis":"IFRS_15","measurement_basis":"TRANSACTION_AMOUNT","reason_code":"SALE","outcome":"SINGLE_DERIVATION","reversal_policy":"NONE","scope":{"scope_type":"COMPANY","tenant_id":"tenant-a","company_id":"` + company.String() + `"},"effective_from":"2026-01-01T00:00:00Z"}}`
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/ufis/rules", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || store.createCalls != 1 {
		t.Fatalf("draft create status=%d calls=%d body=%s", response.Code, store.createCalls, response.Body.String())
	}
	if len(audit.records) != 2 || audit.records[0].Action != "UFIS_DRAFT_CREATED" ||
		audit.records[1].Action != "UFIS_DRAFT_CREATED_COMPLETED" || audit.records[0].Reason != "initial approved configuration" {
		t.Fatalf("draft audit=%#v", audit.records)
	}
}

func TestUFISRejectsCrossTenantDraftScope(t *testing.T) {
	company := uuid.New()
	store := &fakeUFISStore{}
	handler, _, secret := makeUFISHandler(t, company, store)
	mux := http.NewServeMux()
	handler.Register(mux)
	body := `{"reason":"cross-tenant","definition":{"rule_id":"sale","version":"1","name_ar":"sale","description":"sale","event_code":"SALE_REVENUE","eligibility_predicate":{},"recognition_basis":"IFRS_15","measurement_basis":"TRANSACTION_AMOUNT","reason_code":"SALE","outcome":"SINGLE_DERIVATION","reversal_policy":"NONE","scope":{"scope_type":"TENANT","tenant_id":"tenant-other"},"effective_from":"2026-01-01T00:00:00Z"}}`
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/ufis/rules", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || store.createCalls != 0 {
		t.Fatalf("cross-tenant create status=%d calls=%d body=%s", response.Code, store.createCalls, response.Body.String())
	}
}

func TestUFISSelfApprovalConflictIsReturnedAndAudited(t *testing.T) {
	company := uuid.New()
	id := uuid.New()
	store := &fakeUFISStore{
		versions: []UFISVersion{{Kind: UFISRule, ID: id, Status: "DRAFT", CreatedBy: "actor-1",
			CreatedRole: string(security.RoleConfigAdmin), Reason: "created", Definition: json.RawMessage(`{}`)}},
	}

	handler, audit, secret := makeUFISHandler(t, company, store)
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/ufis/rules/"+id.String()+"/publish", strings.NewReader(`{"reason":"publish"}`))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusConflict || store.transitionCalls != 1 {
		t.Fatalf("self-approval status=%d transition calls=%d body=%s", response.Code, store.transitionCalls, response.Body.String())
	}
	if len(audit.records) != 1 || audit.records[0].Action != "UFIS_VERSION_PUBLISHED" {
		t.Fatalf("publish audit=%#v", audit.records)
	}
}

func TestUFISRepublishCreatesNewDraftLinkedToHistoricalVersion(t *testing.T) {
	company := uuid.New()
	id := uuid.New()
	store := &fakeUFISStore{
		versions: []UFISVersion{{Kind: UFISRule, ID: id, Status: "PUBLISHED", CreatedBy: "creator",
			CreatedRole: string(security.RoleConfigAdmin), Reason: "first version",
			Definition: json.RawMessage(`{"rule_id":"sale","version":"1","name_ar":"sale","description":"sale","event_code":"SALE_REVENUE","eligibility_predicate":{},"recognition_basis":"IFRS_15","measurement_basis":"TRANSACTION_AMOUNT","reason_code":"SALE","outcome":"SINGLE_DERIVATION","reversal_policy":"NONE","scope_type":"COMPANY","tenant_id":"tenant-a","company_id":"` + company.String() + `","effective_from":"2026-01-01T00:00:00Z","effective_to":null}`)}},
	}
	handler, audit, secret := makeUFISHandler(t, company, store)
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/ufis/rules/"+id.String()+"/republish",
		strings.NewReader(`{"version":"2","effective_from":"2027-01-01T00:00:00Z","reason":"republish for new period"}`))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || store.createCalls != 1 || store.lastSupersedes == nil || *store.lastSupersedes != id {
		t.Fatalf("republish status=%d calls=%d supersedes=%v body=%s", response.Code, store.createCalls, store.lastSupersedes, response.Body.String())
	}
	if len(audit.records) != 2 || audit.records[0].Reason != "republish for new period" ||
		audit.records[1].Action != "UFIS_VERSION_REPUBLISHED_COMPLETED" {
		t.Fatalf("republish audit=%#v", audit.records)
	}
}
