package admin

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

type fakeEventStore struct {
	listCalls int
	event     EventSummary
}

func (s *fakeEventStore) ListEvents(context.Context, string, uuid.UUID, string, int) ([]EventSummary, error) {
	s.listCalls++
	return []EventSummary{s.event}, nil
}
func (s *fakeEventStore) GetEvent(context.Context, string, uuid.UUID, string) (EventSummary, error) {
	return s.event, nil
}

type fakeReplayRunner struct {
	calls            int
	audit            *fakeAuditStore
	auditCountAtCall int
}

func (r *fakeReplayRunner) Replay(context.Context, string, uuid.UUID, string) error {
	r.calls++
	if r.audit != nil {
		r.auditCountAtCall = len(r.audit.records)
	}
	return nil
}

type fakeReconciliationRunner struct{}

func (fakeReconciliationRunner) Run(_ context.Context, request reconciliation.RunRequest) (reconciliation.Run, error) {
	return reconciliation.Run{ID: request.RunID}, nil
}

type fakeDiscrepancyResolver struct{ calls int }

func (r *fakeDiscrepancyResolver) ResolveDiscrepancy(context.Context, string, uuid.UUID, uuid.UUID, string, string, string) error {
	r.calls++
	return nil
}

type fakeAuditStore struct {
	records []security.AuditRecord
	err     error
}

func (s *fakeAuditStore) Append(_ context.Context, record security.AuditRecord) error {
	if s.err != nil {
		return s.err
	}
	s.records = append(s.records, record)
	return nil
}

func makeHandler(t *testing.T, companyID uuid.UUID) (*Handler, *fakeEventStore, *fakeReplayRunner, *fakeDiscrepancyResolver, *fakeAuditStore, []byte) {
	t.Helper()
	secret := []byte("01234567890123456789012345678901")
	verifier, err := security.NewVerifier(secret)
	if err != nil {
		t.Fatal(err)
	}
	events := &fakeEventStore{event: EventSummary{EventID: "event-1", EventType: "commerce.sale.completed", Status: "TERMINAL_FAILED", CorrelationID: "corr-1"}}
	replay := &fakeReplayRunner{}
	discrepancies := &fakeDiscrepancyResolver{}
	audit := &fakeAuditStore{}
	handler, err := NewHandler(Dependencies{Events: events, Replay: replay, Reconciliation: fakeReconciliationRunner{}, Discrepancies: discrepancies, Audit: audit, Verifier: verifier})
	if err != nil {
		t.Fatal(err)
	}
	return handler, events, replay, discrepancies, audit, secret
}

func TestReadOnlyAuditCannotReplayAndDeniedAttemptIsAudited(t *testing.T) {
	company := uuid.New()
	handler, _, replay, _, audit, secret := makeHandler(t, company)
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/events/event-1/replay?company_id="+company.String(), strings.NewReader(`{"reason":"reviewed failure"}`))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleReadOnlyAudit))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || replay.calls != 0 {
		t.Fatalf("viewer replay status=%d replay calls=%d body=%s", response.Code, replay.calls, response.Body.String())
	}
	if len(audit.records) != 1 || audit.records[0].Action != "AUTHORIZATION_DENIED" {
		t.Fatalf("denied replay audit records = %#v", audit.records)
	}
}

func TestCompanyScopeBlocksCrossCompanyEventListing(t *testing.T) {
	companyA, companyB := uuid.New(), uuid.New()
	handler, events, _, _, audit, secret := makeHandler(t, companyA)
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodGet, "/admin/v1/events?company_id="+companyB.String(), nil)
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, companyA, security.RoleReadOnlyAudit))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || events.listCalls != 0 {
		t.Fatalf("cross-company read status=%d list calls=%d body=%s", response.Code, events.listCalls, response.Body.String())
	}
	if len(audit.records) != 1 || audit.records[0].Action != "AUTHORIZATION_DENIED" {
		t.Fatalf("BOLA denial audit records = %#v", audit.records)
	}
}

func TestEventListingIsTenantScopedAndAudited(t *testing.T) {
	company := uuid.New()
	handler, events, _, _, audit, secret := makeHandler(t, company)
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodGet, "/admin/v1/events?company_id="+company.String(), nil)
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleReadOnlyAudit))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || events.listCalls != 1 || !strings.Contains(response.Body.String(), "event-1") {
		t.Fatalf("scoped read status=%d calls=%d body=%s", response.Code, events.listCalls, response.Body.String())
	}
	if len(audit.records) != 1 || audit.records[0].Action != "EVENTS_LISTED" {
		t.Fatalf("read audit records = %#v", audit.records)
	}
}

func TestAuthorizedReplayIsAuditedBeforeItRuns(t *testing.T) {
	company := uuid.New()
	handler, _, replay, _, audit, secret := makeHandler(t, company)
	replay.audit = audit
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/events/event-1/replay?company_id="+company.String(), strings.NewReader(`{"reason":"reviewed failure"}`))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleReplayOperator))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted || replay.calls != 1 || replay.auditCountAtCall != 1 {
		t.Fatalf("replay response=%d calls=%d audit records before action=%d body=%s", response.Code, replay.calls, replay.auditCountAtCall, response.Body.String())
	}
	if audit.records[0].Action != "EVENT_REPLAY_REQUESTED" || audit.records[0].Reason != "reviewed failure" {
		t.Fatalf("replay audit record=%#v", audit.records[0])
	}
}

func TestReconciliationRunAndResolutionAreAudited(t *testing.T) {
	company := uuid.New()
	handler, _, _, resolver, audit, secret := makeHandler(t, company)
	mux := http.NewServeMux()
	handler.Register(mux)

	requestBody := `{"company_id":"` + company.String() + `","source_system":"pos","ledger_id":"primary","period_start":"2026-06-01T00:00:00Z","period_end":"2026-07-01T00:00:00Z","currency":"SAR","source":[{"source_ref":"src-1","amount":"10.00","currency":"SAR","occurred_at":"2026-06-15T12:00:00Z"}]}`
	runRequest := httptest.NewRequest(http.MethodPost, "/admin/v1/reconciliation/runs", strings.NewReader(requestBody))
	runRequest.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
	runResponse := httptest.NewRecorder()
	mux.ServeHTTP(runResponse, runRequest)
	if runResponse.Code != http.StatusCreated || len(audit.records) != 1 || audit.records[0].Action != "RECONCILIATION_RUN_REQUESTED" {
		t.Fatalf("reconciliation response=%d audit=%#v body=%s", runResponse.Code, audit.records, runResponse.Body.String())
	}

	itemID := uuid.New()
	resolveRequest := httptest.NewRequest(http.MethodPost, "/admin/v1/reconciliation/items/"+itemID.String()+"/resolve?company_id="+company.String(), strings.NewReader(`{"reason":"source checked","evidence_reference":"manifest-42"}`))
	resolveRequest.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
	resolveResponse := httptest.NewRecorder()
	mux.ServeHTTP(resolveResponse, resolveRequest)
	if resolveResponse.Code != http.StatusOK || resolver.calls != 1 || len(audit.records) != 2 || audit.records[1].Action != "DISCREPANCY_RESOLUTION_REQUESTED" {
		t.Fatalf("resolution response=%d resolver calls=%d audit=%#v body=%s", resolveResponse.Code, resolver.calls, audit.records, resolveResponse.Body.String())
	}
}

func TestAdminFailsClosedWhenDeniedActionCannotBeAudited(t *testing.T) {
	company := uuid.New()
	handler, events, replay, _, audit, secret := makeHandler(t, company)
	audit.err = errors.New("audit database unavailable")
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/events/event-1/replay?company_id="+company.String(), strings.NewReader(`{"reason":"reviewed failure"}`))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleReadOnlyAudit))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || replay.calls != 0 || events.listCalls != 0 {
		t.Fatalf("audit failure response=%d replay calls=%d event queries=%d body=%s", response.Code, replay.calls, events.listCalls, response.Body.String())
	}
}

func TestResolutionRequiresReasonAndEvidence(t *testing.T) {
	company := uuid.New()
	handler, _, _, resolver, audit, secret := makeHandler(t, company)
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/reconciliation/items/"+uuid.NewString()+"/resolve?company_id="+company.String(), strings.NewReader(`{"reason":"source checked","evidence_reference":""}`))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || resolver.calls != 0 || len(audit.records) != 0 {
		t.Fatalf("resolution response=%d resolver calls=%d audit count=%d body=%s", response.Code, resolver.calls, len(audit.records), response.Body.String())
	}
}

func signedToken(t *testing.T, secret []byte, company uuid.UUID, role security.Role) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{"sub": "actor-1", "tenant_id": "tenant-a", "company_ids": []string{company.String()}, "roles": []security.Role{role}, "exp": time.Now().Add(time.Hour).Unix()})
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
