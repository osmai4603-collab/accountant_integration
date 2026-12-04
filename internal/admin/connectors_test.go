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
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

type fakeConnectorAdminStore struct {
	systems   map[uuid.UUID]connectors.ConnectedSystem
	createErr error
}

func (s *fakeConnectorAdminStore) List(_ context.Context, tenant string, company uuid.UUID) ([]connectors.ConnectedSystem, error) {
	result := make([]connectors.ConnectedSystem, 0)
	for _, system := range s.systems {
		if system.TenantID == tenant && system.CompanyID == company {
			result = append(result, system)
		}
	}
	return result, nil
}

func (s *fakeConnectorAdminStore) Get(_ context.Context, tenant string, company, id uuid.UUID) (connectors.ConnectedSystem, error) {
	system, ok := s.systems[id]
	if !ok || system.TenantID != tenant || system.CompanyID != company {
		return connectors.ConnectedSystem{}, ErrConnectorSystemNotFound
	}
	return system, nil
}

func (s *fakeConnectorAdminStore) Create(_ context.Context, registration ConnectorRegistration) (connectors.ConnectedSystem, error) {
	if s.createErr != nil {
		return connectors.ConnectedSystem{}, s.createErr
	}
	system := registration.System
	system.SecretConfigured = true
	system.CreatedAt, system.UpdatedAt = time.Now().UTC(), time.Now().UTC()
	s.systems[system.ID] = system
	return system, nil
}

func (s *fakeConnectorAdminStore) RotateSecret(_ context.Context, tenant string, company, id uuid.UUID, _ string, grace time.Time) (connectors.ConnectedSystem, error) {
	system, err := s.Get(context.Background(), tenant, company, id)
	if err != nil {
		return connectors.ConnectedSystem{}, err
	}
	system.SecretGraceUntil = &grace
	s.systems[id] = system
	return system, nil
}

func (s *fakeConnectorAdminStore) SetStatus(_ context.Context, tenant string, company, id uuid.UUID, status connectors.SystemStatus) (connectors.ConnectedSystem, error) {
	system, err := s.Get(context.Background(), tenant, company, id)
	if err != nil {
		return connectors.ConnectedSystem{}, err
	}
	system.Status = status
	s.systems[id] = system
	return system, nil
}

type fakeConnectorChecker struct {
	calls int
	err   error
}

func (c *fakeConnectorChecker) CheckSystem(context.Context, connectors.ConnectedSystem) error {
	c.calls++
	return c.err
}

func TestConnectorAdminLifecycleIsScopedAndAudited(t *testing.T) {
	company := uuid.New()
	store := &fakeConnectorAdminStore{systems: make(map[uuid.UUID]connectors.ConnectedSystem)}
	checker := &fakeConnectorChecker{}
	audit := &fakeAuditStore{}
	secret := []byte("01234567890123456789012345678901")
	verifier, err := security.NewVerifier(secret)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(Dependencies{
		Events: &fakeEventStore{}, Replay: &fakeReplayRunner{}, Reconciliation: fakeReconciliationRunner{},
		Discrepancies: &fakeDiscrepancyResolver{}, Connectors: store, ConnectorChecker: checker,
		ConnectorSecretGrace: 5 * time.Minute, Audit: audit, Verifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleConfigAdmin))
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	create := call(http.MethodPost, "/admin/v1/connectors/systems",
		`{"company_id":"`+company.String()+`","source_system":"pos-a","system_type":"POS","allowed_ledger_ids":["ledger-1"],"secret_ref":"vault/pos-a","connector_type":"WEBHOOK","settings":{},"reason":"onboard"}`)
	if create.Code != http.StatusCreated || strings.Contains(create.Body.String(), "vault/pos-a") {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	var created connectors.ConnectedSystem
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.TenantID != "tenant-a" || !created.SecretConfigured || len(created.AllowedLedgerIDs) != 1 {
		t.Fatalf("created system = %#v", created)
	}

	list := call(http.MethodGet, "/admin/v1/connectors/systems?company_id="+company.String(), "")
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), "vault/pos-a") {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}
	rotate := call(http.MethodPost, "/admin/v1/connectors/systems/"+created.ID.String()+"/rotate-secret?company_id="+company.String(),
		`{"new_secret_ref":"vault/pos-a-v2","reason":"routine rotation"}`)
	if rotate.Code != http.StatusOK || strings.Contains(rotate.Body.String(), "vault/pos-a-v2") {
		t.Fatalf("rotation status=%d body=%s", rotate.Code, rotate.Body.String())
	}
	for _, action := range []struct {
		path string
		want connectors.SystemStatus
	}{
		{"/suspend", connectors.SystemSuspended},
		{"/activate", connectors.SystemActive},
	} {
		response := call(http.MethodPost, "/admin/v1/connectors/systems/"+created.ID.String()+action.path+"?company_id="+company.String(),
			`{"reason":"operator request"}`)
		if response.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", action.path, response.Code, response.Body.String())
		}
		system, _ := store.Get(context.Background(), "tenant-a", company, created.ID)
		if system.Status != action.want {
			t.Fatalf("%s status=%s, want %s", action.path, system.Status, action.want)
		}
	}
	check := call(http.MethodPost, "/admin/v1/connectors/systems/"+created.ID.String()+"/check?company_id="+company.String(), "")
	if check.Code != http.StatusOK || checker.calls != 1 {
		t.Fatalf("check status=%d calls=%d body=%s", check.Code, checker.calls, check.Body.String())
	}
	if len(audit.records) < 9 {
		t.Fatalf("audit record count=%d, want all lifecycle operations logged", len(audit.records))
	}
	for _, record := range audit.records {
		if strings.Contains(string(record.BeforeState), "vault/") || strings.Contains(string(record.AfterState), "vault/") {
			t.Fatalf("secret reference leaked to audit state: %#v", record)
		}
	}
}

func TestConnectorAdminRequiresConfigAdminAndFailsClosedOnAuditError(t *testing.T) {
	company := uuid.New()
	store := &fakeConnectorAdminStore{systems: make(map[uuid.UUID]connectors.ConnectedSystem)}
	audit := &fakeAuditStore{err: errors.New("audit unavailable")}
	secret := []byte("01234567890123456789012345678901")
	verifier, _ := security.NewVerifier(secret)
	handler, err := NewHandler(Dependencies{
		Events: &fakeEventStore{}, Replay: &fakeReplayRunner{}, Reconciliation: fakeReconciliationRunner{},
		Discrepancies: &fakeDiscrepancyResolver{}, Connectors: store, Audit: audit, Verifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	request := httptest.NewRequest(http.MethodPost, "/admin/v1/connectors/systems",
		strings.NewReader(`{"company_id":"`+company.String()+`","source_system":"pos","system_type":"POS","allowed_ledger_ids":["l1"],"secret_ref":"ref","reason":"register"}`))
	request.Header.Set("Authorization", "Bearer "+signedToken(t, secret, company, security.RoleReadOnlyAudit))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || len(store.systems) != 0 {
		t.Fatalf("denied/audit failure status=%d systems=%d body=%s", response.Code, len(store.systems), response.Body.String())
	}
}
