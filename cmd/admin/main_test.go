package main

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
	"github.com/osmai4603-collab/accountant_integration/internal/admin"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
	"github.com/osmai4603-collab/accountant_integration/internal/server"
)

const (
	adminTestSecret      = "01234567890123456789012345678901"
	adminTestStatusToken = "abcdefghijabcdefghijabcdefghij01"
	adminTestStatusURL   = "https://worker.internal:8081"
)

type stubEventStore struct {
	event     admin.EventSummary
	listCalls int
}

func (s *stubEventStore) ListEvents(context.Context, admin.EventQuery) (admin.EventPage, error) {
	s.listCalls++
	return admin.EventPage{Events: []admin.EventSummary{s.event}}, nil
}

func (s *stubEventStore) GetEvent(context.Context, string, uuid.UUID, string) (admin.EventSummary, error) {
	return s.event, nil
}

type stubReplayRunner struct {
	calls int
	err   error
}

func (r *stubReplayRunner) Replay(context.Context, string, uuid.UUID, string) error {
	r.calls++
	return r.err
}

type stubReconciliationRunner struct{}

func (stubReconciliationRunner) Run(_ context.Context, request reconciliation.RunRequest) (reconciliation.Run, error) {
	return reconciliation.Run{ID: request.RunID}, nil
}

type stubDiscrepancyResolver struct{ calls int }

func (r *stubDiscrepancyResolver) ResolveDiscrepancy(context.Context, string, uuid.UUID, uuid.UUID, string, string, string) error {
	r.calls++
	return nil
}

type recordingAuditStore struct{ records []security.AuditRecord }

func (s *recordingAuditStore) Append(_ context.Context, record security.AuditRecord) error {
	s.records = append(s.records, record)
	return nil
}

func TestRunRejectsIncompleteStartupConfiguration(t *testing.T) {
	tests := []struct {
		name        string
		integration string
		statusURL   string
		statusToken string
		secret      string
		want        string
	}{
		{name: "missing integration DSN", statusURL: adminTestStatusURL, statusToken: adminTestStatusToken, secret: adminTestSecret, want: "INTEGRATION_DB_DSN"},
		{name: "missing engine status URL", integration: "postgres://integration", statusToken: adminTestStatusToken, secret: adminTestSecret, want: "ENGINE_STATUS_BASE_URL"},
		{name: "missing engine status token", integration: "postgres://integration", statusURL: adminTestStatusURL, secret: adminTestSecret, want: "ENGINE_STATUS_AUTH_TOKEN"},
		{name: "short HMAC secret", integration: "postgres://integration", statusURL: adminTestStatusURL, statusToken: adminTestStatusToken, secret: "too-short", want: "at least 32 bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("INTEGRATION_DB_DSN", tt.integration)
			t.Setenv("ENGINE_STATUS_BASE_URL", tt.statusURL)
			t.Setenv("ENGINE_STATUS_AUTH_TOKEN", tt.statusToken)
			t.Setenv("ADMIN_TOKEN_HMAC_SECRET", tt.secret)
			err := run()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("run() error = %v; want error containing %q", err, tt.want)
			}
		})
	}
}

func TestRunRejectsMalformedDatabaseDSNs(t *testing.T) {
	tests := []struct {
		name        string
		integration string
		statusURL   string
		want        string
	}{
		{name: "integration pool", integration: "postgres://%zz", statusURL: adminTestStatusURL, want: "integration database pool"},
		{name: "engine status URL", integration: "postgres://localhost/integration?sslmode=disable", statusURL: "ftp://worker.internal", want: "engine status base URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("INTEGRATION_DB_DSN", tt.integration)
			t.Setenv("ENGINE_STATUS_BASE_URL", tt.statusURL)
			t.Setenv("ENGINE_STATUS_AUTH_TOKEN", adminTestStatusToken)
			t.Setenv("ADMIN_TOKEN_HMAC_SECRET", adminTestSecret)
			err := run()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("run() error = %v; want error containing %q", err, tt.want)
			}
		})
	}
}

func TestAdminHealthEndpointsFollowLifecycle(t *testing.T) {
	mux, _, _, _, health, _ := newAdminTestServer(t)

	assertProbe(t, mux, "/livez", http.StatusOK)
	assertProbe(t, mux, "/readyz", http.StatusServiceUnavailable)
	assertProbe(t, mux, "/startupz", http.StatusServiceUnavailable)

	health.MarkStarted()
	health.MarkReady()
	assertProbe(t, mux, "/livez", http.StatusOK)
	assertProbe(t, mux, "/readyz", http.StatusOK)
	assertProbe(t, mux, "/startupz", http.StatusOK)
	assertProbe(t, mux, "/admin/v1/health/live", http.StatusOK)
	assertProbe(t, mux, "/admin/v1/health/ready", http.StatusOK)

	health.BeginDrain()
	assertProbe(t, mux, "/livez", http.StatusOK)
	assertProbe(t, mux, "/readyz", http.StatusServiceUnavailable)
}

func TestAdminRejectsMissingAndInvalidTokens(t *testing.T) {
	company := uuid.New()
	tests := []struct {
		name   string
		header string
	}{
		{name: "missing bearer token"},
		{name: "malformed bearer token", header: "Bearer not-a-token"},
		{name: "bad signature", header: "Bearer " + signedAdminToken(t, []byte("fedcba9876543210fedcba9876543210"), "tenant-a", []uuid.UUID{company}, security.RoleReadOnlyAudit)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux, _, _, _, _, _ := newAdminTestServer(t)
			request := httptest.NewRequest(http.MethodGet, "/admin/v1/events?company_id="+company.String(), nil)
			if tt.header != "" {
				request.Header.Set("Authorization", tt.header)
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d; want %d; body=%s", response.Code, http.StatusUnauthorized, response.Body.String())
			}
		})
	}
}

func TestAdminRejectsConflictingRolesForSeparationOfDuties(t *testing.T) {
	company := uuid.New()
	mux, _, _, _, _, secret := newAdminTestServer(t)
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/events/event-1/replay?company_id="+company.String(), strings.NewReader(`{"reason":"reviewed"}`))
	request.Header.Set("Authorization", "Bearer "+signedAdminToken(t, secret, "tenant-a", []uuid.UUID{company},
		security.RoleReadOnlyAudit, security.RoleReplayOperator))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("SoD status = %d; want %d; body=%s", response.Code, http.StatusForbidden, response.Body.String())
	}
}

func TestAdminRejectsCrossCompanyAccessAsBOLA(t *testing.T) {
	companyA, companyB := uuid.New(), uuid.New()
	mux, events, _, _, _, secret := newAdminTestServer(t)
	request := httptest.NewRequest(http.MethodGet, "/admin/v1/events?company_id="+companyB.String(), nil)
	request.Header.Set("Authorization", "Bearer "+signedAdminToken(t, secret, "tenant-a", []uuid.UUID{companyA}, security.RoleReadOnlyAudit))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || events.listCalls != 0 {
		t.Fatalf("BOLA status = %d list calls = %d; body=%s", response.Code, events.listCalls, response.Body.String())
	}
}

func TestAdminAllowsTenantScopedRequestAndAuditsIt(t *testing.T) {
	company := uuid.New()
	mux, events, _, _, _, secret := newAdminTestServer(t)
	request := httptest.NewRequest(http.MethodGet, "/admin/v1/events?company_id="+company.String(), nil)
	request.Header.Set("Authorization", "Bearer "+signedAdminToken(t, secret, "tenant-a", []uuid.UUID{company}, security.RoleReadOnlyAudit))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || events.listCalls != 1 {
		t.Fatalf("status = %d list calls = %d; body=%s", response.Code, events.listCalls, response.Body.String())
	}
}

func TestAdminReplayReturns503WhenEngineStatusUnavailable(t *testing.T) {
	company := uuid.New()
	mux, _, replay, _, _, secret := newAdminTestServer(t)
	replay.err = errors.New("statusclient: engine status request failed: connection refused")
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/events/event-1/replay?company_id="+company.String(), strings.NewReader(`{"reason":"reviewed"}`))
	request.Header.Set("Authorization", "Bearer "+signedAdminToken(t, secret, "tenant-a", []uuid.UUID{company}, security.RoleReplayOperator))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d; want %d; body=%s", response.Code, http.StatusServiceUnavailable, response.Body.String())
	}
	if replay.calls != 1 {
		t.Fatalf("replay calls = %d; want 1", replay.calls)
	}
}

func newAdminTestServer(t *testing.T) (*http.ServeMux, *stubEventStore, *stubReplayRunner, *stubDiscrepancyResolver, *server.HealthRegistry, []byte) {
	t.Helper()
	secret := []byte(adminTestSecret)
	verifier, err := security.NewVerifier(secret)
	if err != nil {
		t.Fatal(err)
	}
	events := &stubEventStore{event: admin.EventSummary{EventID: "event-1", EventType: "commerce.sale.completed", Status: "TERMINAL_FAILED"}}
	replay := &stubReplayRunner{}
	discrepancies := &stubDiscrepancyResolver{}
	audit := &recordingAuditStore{}
	handler, err := admin.NewHandler(admin.Dependencies{
		Events: events, Replay: replay, Reconciliation: stubReconciliationRunner{},
		Discrepancies: discrepancies, Audit: audit, Verifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	health := server.NewHealthRegistry("accountant-integration-admin", func(context.Context) error { return nil })
	mux := http.NewServeMux()
	health.Register(mux, "/livez", "/readyz", "/startupz")
	health.Register(mux, "/admin/v1/health/live", "/admin/v1/health/ready", "")
	handler.Register(mux)
	return mux, events, replay, discrepancies, health, secret
}

func assertProbe(t *testing.T, mux *http.ServeMux, path string, want int) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != want {
		t.Fatalf("%s status = %d; want %d; body=%s", path, response.Code, want, response.Body.String())
	}
}

func signedAdminToken(t *testing.T, secret []byte, tenant string, companies []uuid.UUID, roles ...security.Role) string {
	t.Helper()
	companyIDs := make([]string, 0, len(companies))
	for _, company := range companies {
		companyIDs = append(companyIDs, company.String())
	}
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{
		"sub": "actor-1", "tenant_id": tenant, "company_ids": companyIDs,
		"roles": roles, "exp": time.Now().Add(time.Hour).Unix(),
	})
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
