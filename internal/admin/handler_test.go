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
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

type fakeEventStore struct {
	listCalls int
	query     EventQuery
	page      EventPage
	event     EventSummary
	err       error
}

func (s *fakeEventStore) ListEvents(_ context.Context, query EventQuery) (EventPage, error) {
	s.listCalls++
	s.query = query
	if s.err != nil {
		return EventPage{}, s.err
	}
	if s.page.Events != nil || s.page.NextCursor != nil {
		return s.page, nil
	}
	return EventPage{Events: []EventSummary{s.event}}, nil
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

func TestEventListingSupportsCursorAndTimeFilters(t *testing.T) {
	company := uuid.New()
	handler, events, _, _, audit, secret := makeHandler(t, company)
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	cursorAt := time.Date(2026, 12, 3, 9, 30, 0, 0, time.UTC)
	next := EventCursor{ReceivedAt: cursorAt, EventID: "event-2"}
	events.page = EventPage{
		Events:     []EventSummary{{EventID: "event-2", EventType: "commerce.sale.completed", Status: "POSTED", CorrelationID: "corr-2", ReceivedAt: cursorAt}},
		NextCursor: &next,
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	values := url.Values{
		"company_id": {company.String()},
		"limit":      {"2"},
		"status":     {"POSTED"},
		"from":       {from.Format(time.RFC3339)},
		"to":         {to.Format(time.RFC3339)},
		"cursor":     {EncodeSignedEventCursor(handler.service.cursorSecret, "tenant-a", company, EventCursor{ReceivedAt: cursorAt.Add(time.Hour), EventID: "event-9"})},
	}
	request := httptest.NewRequest(http.MethodGet, "/admin/v1/events?"+values.Encode(), nil)
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleReadOnlyAudit))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || events.listCalls != 1 {
		t.Fatalf("status=%d list calls=%d body=%s", response.Code, events.listCalls, response.Body.String())
	}
	query := events.query
	if query.Limit != 2 || query.Status != "POSTED" || !query.From.Equal(from) || !query.To.Equal(to) {
		t.Fatalf("query = %#v", query)
	}
	if query.Cursor == nil || !query.Cursor.ReceivedAt.Equal(cursorAt.Add(time.Hour)) || query.Cursor.EventID != "event-9" {
		t.Fatalf("cursor = %#v", query.Cursor)
	}
	var body struct {
		Events     []EventSummary `json:"events"`
		NextCursor string         `json:"next_cursor"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v body=%s", err, response.Body.String())
	}
	if len(body.Events) != 1 || body.Events[0].EventID != "event-2" {
		t.Fatalf("events = %#v", body.Events)
	}
	if want := EncodeSignedEventCursor(handler.service.cursorSecret, "tenant-a", company, next); body.NextCursor != want {
		t.Fatalf("next_cursor = %q; want %q", body.NextCursor, want)
	}
	if len(audit.records) != 1 || audit.records[0].Action != "EVENTS_LISTED" {
		t.Fatalf("audit records = %#v", audit.records)
	}
}

func TestEventListingNormalizesLimitAndOmitsNextCursor(t *testing.T) {
	tests := []struct {
		name  string
		limit string
		want  int
	}{
		{name: "omitted", want: DefaultEventPageLimit},
		{name: "zero", limit: "0", want: DefaultEventPageLimit},
		{name: "non-numeric", limit: "abc", want: DefaultEventPageLimit},
		{name: "above cap", limit: "101", want: DefaultEventPageLimit},
		{name: "maximum", limit: "100", want: MaxEventPageLimit},
		{name: "minimum", limit: "1", want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			company := uuid.New()
			handler, events, _, _, _, secret := makeHandler(t, company)
			values := url.Values{"company_id": {company.String()}}
			if tt.limit != "" {
				values.Set("limit", tt.limit)
			}
			mux := http.NewServeMux()
			handler.Register(mux)
			request := httptest.NewRequest(http.MethodGet, "/admin/v1/events?"+values.Encode(), nil)
			request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleReadOnlyAudit))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusOK || events.query.Limit != tt.want {
				t.Fatalf("status=%d limit=%d want=%d body=%s", response.Code, events.query.Limit, tt.want, response.Body.String())
			}
			if strings.Contains(response.Body.String(), "next_cursor") {
				t.Fatalf("unexpected next_cursor in body=%s", response.Body.String())
			}
		})
	}
}

func TestEventListingRejectsInvalidCursorAndTimeRange(t *testing.T) {
	tests := []struct {
		name   string
		values url.Values
		code   string
	}{
		{name: "unparseable from", values: url.Values{"from": {"not-a-time"}}, code: "INVALID_TIME_RANGE"},
		{name: "from after to", values: url.Values{"from": {"2026-12-05T00:00:00Z"}, "to": {"2026-12-01T00:00:00Z"}}, code: "INVALID_TIME_RANGE"},
		{name: "equal from and to", values: url.Values{"from": {"2026-12-01T00:00:00Z"}, "to": {"2026-12-01T00:00:00Z"}}, code: "INVALID_TIME_RANGE"},
		{name: "malformed cursor", values: url.Values{"cursor": {"not-a-cursor"}}, code: "INVALID_CURSOR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			company := uuid.New()
			handler, events, _, _, audit, secret := makeHandler(t, company)
			tt.values.Set("company_id", company.String())
			mux := http.NewServeMux()
			handler.Register(mux)
			request := httptest.NewRequest(http.MethodGet, "/admin/v1/events?"+tt.values.Encode(), nil)
			request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleReadOnlyAudit))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), tt.code) {
				t.Fatalf("status=%d body=%s; want 400 %s", response.Code, response.Body.String(), tt.code)
			}
			if events.listCalls != 0 || len(audit.records) != 0 {
				t.Fatalf("list calls=%d audit records=%#v; want no query and no audit", events.listCalls, audit.records)
			}
		})
	}
}

func TestEventCursorRoundTripAndRejectsMalformedValues(t *testing.T) {
	receivedAt := time.Date(2026, 12, 3, 9, 30, 0, 123000000, time.UTC)
	decoded, err := DecodeEventCursor(EncodeEventCursor(EventCursor{ReceivedAt: receivedAt, EventID: "event-1"}))
	if err != nil || !decoded.ReceivedAt.Equal(receivedAt) || decoded.EventID != "event-1" {
		t.Fatalf("round trip cursor=%#v err=%v", decoded, err)
	}
	encode := func(payload map[string]any) string {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	tests := []struct {
		name  string
		value string
	}{
		{name: "empty", value: ""},
		{name: "not base64", value: "%%%"},
		{name: "not json", value: base64.RawURLEncoding.EncodeToString([]byte("not-json"))},
		{name: "wrong version", value: encode(map[string]any{"v": 2, "received_at": receivedAt.Format(time.RFC3339Nano), "event_id": "event-1"})},
		{name: "missing timestamp", value: encode(map[string]any{"v": 1, "event_id": "event-1"})},
		{name: "missing event id", value: encode(map[string]any{"v": 1, "received_at": receivedAt.Format(time.RFC3339Nano)})},
		{name: "oversized", value: strings.Repeat("a", maxEventCursorLength+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := DecodeEventCursor(tt.value); !errors.Is(err, ErrInvalidEventCursor) {
				t.Fatalf("DecodeEventCursor(%q) error = %v; want ErrInvalidEventCursor", tt.value, err)
			}
		})
	}
}

func signedToken(t *testing.T, secret []byte, company uuid.UUID, role security.Role) string {
	return signedTokenForTenant(t, secret, "tenant-a", company, role)
}

func signedTokenForTenant(t *testing.T, secret []byte, tenantID string, company uuid.UUID, role security.Role) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{"sub": "actor-1", "tenant_id": tenantID, "company_ids": []string{company.String()}, "roles": []security.Role{role}, "exp": time.Now().Add(time.Hour).Unix()})
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestEventListingRejectsTamperedAndCrossScopeCursors(t *testing.T) {
	companyA := uuid.New()
	companyB := uuid.New()
	jwtSecret := []byte("01234567890123456789012345678901")
	cursorSecret := []byte("cursor-hmac-secret-32-bytes-long")
	verifier, err := security.NewVerifier(jwtSecret)
	if err != nil {
		t.Fatal(err)
	}
	events := &fakeEventStore{event: EventSummary{EventID: "event-1", EventType: "commerce.sale.completed", Status: "POSTED", CorrelationID: "corr-1"}}
	audit := &fakeAuditStore{}
	handler, err := NewHandler(Dependencies{
		Events:           events,
		Replay:           &fakeReplayRunner{},
		Reconciliation:   fakeReconciliationRunner{},
		Discrepancies:    &fakeDiscrepancyResolver{},
		Audit:            audit,
		Verifier:         verifier,
		CursorHMACSecret: cursorSecret,
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	validCursorAt := time.Date(2026, 12, 3, 9, 30, 0, 0, time.UTC)
	validCursor := EncodeSignedEventCursor(cursorSecret, "tenant-a", companyA, EventCursor{ReceivedAt: validCursorAt, EventID: "event-1"})
	payloadPart, sigPart, ok := strings.Cut(validCursor, ".")
	if !ok {
		t.Fatalf("unexpected signed cursor format: %q", validCursor)
	}
	tamperedPayload := EncodeEventCursor(EventCursor{ReceivedAt: validCursorAt.Add(time.Minute), EventID: "event-999"}) + "." + sigPart
	tamperedSig := payloadPart + "." + strings.Repeat("A", len(sigPart))
	unsignedCursor := payloadPart
	forgedSecretCursor := EncodeSignedEventCursor([]byte("wrong-secret-0123456789012345678"), "tenant-a", companyA, EventCursor{ReceivedAt: validCursorAt, EventID: "event-1"})

	tests := []struct {
		name      string
		tenantID  string
		companyID uuid.UUID
		cursor    string
	}{
		{name: "unsigned cursor", tenantID: "tenant-a", companyID: companyA, cursor: unsignedCursor},
		{name: "tampered payload", tenantID: "tenant-a", companyID: companyA, cursor: tamperedPayload},
		{name: "tampered signature", tenantID: "tenant-a", companyID: companyA, cursor: tamperedSig},
		{name: "forged with wrong secret", tenantID: "tenant-a", companyID: companyA, cursor: forgedSecretCursor},
		{name: "cross-company cursor", tenantID: "tenant-a", companyID: companyB, cursor: validCursor},
		{name: "cross-tenant cursor", tenantID: "tenant-b", companyID: companyA, cursor: validCursor},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events.listCalls = 0
			audit.records = nil
			values := url.Values{
				"company_id": {tt.companyID.String()},
				"cursor":     {tt.cursor},
			}
			req := httptest.NewRequest(http.MethodGet, "/admin/v1/events?"+values.Encode(), nil)
			req.Header.Set("Authorization", "Bearer "+signedTokenForTenant(t, jwtSecret, tt.tenantID, tt.companyID, security.RoleReadOnlyAudit))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "INVALID_CURSOR") {
				t.Fatalf("status=%d body=%s; want 400 INVALID_CURSOR", rec.Code, rec.Body.String())
			}
			if events.listCalls != 0 || len(audit.records) != 0 {
				t.Fatalf("list calls=%d audit records=%d; want 0 before DB/audit access", events.listCalls, len(audit.records))
			}
		})
	}
}

func TestEventListingEndToEndSignedCursorRoundTrip(t *testing.T) {
	company := uuid.New()
	jwtSecret := []byte("01234567890123456789012345678901")
	cursorSecret := []byte("cursor-hmac-secret-32-bytes-long")
	verifier, err := security.NewVerifier(jwtSecret)
	if err != nil {
		t.Fatal(err)
	}
	nextAt := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	events := &fakeEventStore{
		page: EventPage{
			Events:     []EventSummary{{EventID: "event-10", EventType: "commerce.sale.completed", Status: "POSTED", CorrelationID: "corr-10", ReceivedAt: nextAt}},
			NextCursor: &EventCursor{ReceivedAt: nextAt, EventID: "event-10"},
		},
	}
	audit := &fakeAuditStore{}
	handler, err := NewHandler(Dependencies{
		Events:           events,
		Replay:           &fakeReplayRunner{},
		Reconciliation:   fakeReconciliationRunner{},
		Discrepancies:    &fakeDiscrepancyResolver{},
		Audit:            audit,
		Verifier:         verifier,
		CursorHMACSecret: cursorSecret,
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)

	req1 := httptest.NewRequest(http.MethodGet, "/admin/v1/events?company_id="+company.String(), nil)
	req1.Header.Set("Authorization", "Bearer "+signedToken(t, jwtSecret, company, security.RoleReadOnlyAudit))
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("page 1 status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	var page1 struct {
		NextCursor string `json:"next_cursor"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &page1); err != nil {
		t.Fatalf("decode page 1: %v", err)
	}
	if page1.NextCursor == "" {
		t.Fatal("expected non-empty next_cursor")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/admin/v1/events?company_id="+company.String()+"&cursor="+url.QueryEscape(page1.NextCursor), nil)
	req2.Header.Set("Authorization", "Bearer "+signedToken(t, jwtSecret, company, security.RoleReadOnlyAudit))
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("page 2 status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if events.query.Cursor == nil || !events.query.Cursor.ReceivedAt.Equal(nextAt) || events.query.Cursor.EventID != "event-10" {
		t.Fatalf("page 2 query cursor = %#v; want (%v, event-10)", events.query.Cursor, nextAt)
	}
}

func TestSignedEventCursorHelpers(t *testing.T) {
	secret := []byte("cursor-hmac-secret-32-bytes-long")
	companyA := uuid.New()
	companyB := uuid.New()
	receivedAt := time.Date(2026, 12, 3, 9, 30, 0, 123000000, time.UTC)
	cursor := EventCursor{ReceivedAt: receivedAt, EventID: "event-1"}

	signed := EncodeSignedEventCursor(secret, "tenant-a", companyA, cursor)
	decoded, err := DecodeSignedEventCursor(secret, "tenant-a", companyA, signed)
	if err != nil || !decoded.ReceivedAt.Equal(receivedAt) || decoded.EventID != "event-1" {
		t.Fatalf("DecodeSignedEventCursor = %#v, %v", decoded, err)
	}

	if _, err := DecodeSignedEventCursor(secret, "tenant-b", companyA, signed); !errors.Is(err, ErrInvalidEventCursor) {
		t.Fatalf("cross-tenant error = %v; want ErrInvalidEventCursor", err)
	}
	if _, err := DecodeSignedEventCursor(secret, "tenant-a", companyB, signed); !errors.Is(err, ErrInvalidEventCursor) {
		t.Fatalf("cross-company error = %v; want ErrInvalidEventCursor", err)
	}
	if _, err := DecodeSignedEventCursor(nil, "tenant-a", companyA, signed); !errors.Is(err, ErrInvalidEventCursor) {
		t.Fatalf("empty secret error = %v; want ErrInvalidEventCursor", err)
	}
}
