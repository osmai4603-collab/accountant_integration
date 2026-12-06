package connectors

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	testutil "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/testutil"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/admin"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	orchestrationpostgres "github.com/osmai4603-collab/accountant_integration/internal/persistence/postgres/orchestration"

	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func TestP12ConnectorCheckpointImportAndEncryptedTokenStores(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	systemID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO connected_systems (
			id, tenant_id, company_id, source_system, system_type, status, secret_ref, allowed_ledger_ids
		) VALUES ($1,'tenant-p12',$2,'p12-pos','POS','ACTIVE','secret-ref',$3)`,
		systemID, uuid.New(), []string{"ledger-p12"}); err != nil {
		t.Fatal(err)
	}

	checkpoints, err := NewConnectorCheckpointStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	state, err := checkpoints.Load(ctx, systemID)
	if err != nil || string(state) != `{}` {
		t.Fatalf("initial checkpoint=%s error=%v", state, err)
	}
	next := json.RawMessage(`{"cursor":"event-42"}`)
	if err := checkpoints.Save(ctx, systemID, json.RawMessage(`{}`), next); err != nil {
		t.Fatal(err)
	}
	if err := checkpoints.Save(ctx, systemID, json.RawMessage(`{}`), json.RawMessage(`{"cursor":"stale"}`)); !errors.Is(err, connectors.ErrCheckpointConflict) {
		t.Fatalf("stale checkpoint save error=%v, want conflict", err)
	}
	state, err = checkpoints.Load(ctx, systemID)
	var stateValue map[string]string
	if err != nil || json.Unmarshal(state, &stateValue) != nil || stateValue["cursor"] != "event-42" {
		t.Fatalf("saved checkpoint=%s error=%v", state, err)
	}

	pullLeases, err := NewConnectorPullLeaseStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := pullLeases.Claim(ctx, systemID, "worker-a", time.Minute)
	if err != nil || !claimed {
		t.Fatalf("first pull lease Claim() claimed=%v error=%v", claimed, err)
	}
	claimed, err = pullLeases.Claim(ctx, systemID, "worker-b", time.Minute)
	if err != nil || claimed {
		t.Fatalf("concurrent pull lease Claim() claimed=%v error=%v", claimed, err)
	}
	if err := pullLeases.Release(ctx, systemID, "worker-a"); err != nil {
		t.Fatal(err)
	}
	claimed, err = pullLeases.Claim(ctx, systemID, "worker-b", time.Minute)
	if err != nil || !claimed {
		t.Fatalf("pull lease after release Claim() claimed=%v error=%v", claimed, err)
	}
	if err := pullLeases.Release(ctx, systemID, "worker-b"); err != nil {
		t.Fatal(err)
	}

	imports, err := NewConnectorFileImportStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	checksum := strings.Repeat("a", 64)
	token, err := imports.Claim(ctx, systemID, checksum, time.Minute)
	if err != nil || token == uuid.Nil {
		t.Fatalf("Claim() token=%s error=%v", token, err)
	}
	if _, err := imports.Claim(ctx, systemID, checksum, time.Minute); !errors.Is(err, connectors.ErrFileImportInProgress) {
		t.Fatalf("concurrent Claim() error=%v", err)
	}
	if err := imports.Complete(ctx, systemID, checksum, token); err != nil {
		t.Fatal(err)
	}
	if _, err := imports.Claim(ctx, systemID, checksum, time.Minute); !errors.Is(err, connectors.ErrFileAlreadyImported) {
		t.Fatalf("completed duplicate Claim() error=%v", err)
	}

	cipher, err := connectors.NewAESGCMTokenCipher([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatal(err)
	}
	tokenStore, err := NewPostgresOAuthTokenStore(pool, cipher)
	if err != nil {
		t.Fatal(err)
	}
	want := connectors.OAuthToken{
		AccessToken: "very-secret-access-token", RefreshToken: "rotated-refresh-token",
		TokenType: "Bearer", ExpiresAt: time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond),
	}
	if err := tokenStore.Save(ctx, systemID, want); err != nil {
		t.Fatal(err)
	}
	var accessCipher, refreshCipher []byte
	if err := pool.QueryRow(ctx, `SELECT access_token_ciphertext, refresh_token_ciphertext FROM connector_oauth_tokens WHERE connected_system_id=$1`,
		systemID).Scan(&accessCipher, &refreshCipher); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(accessCipher), want.AccessToken) || strings.Contains(string(refreshCipher), want.RefreshToken) {
		t.Fatal("OAuth token was stored as plaintext")
	}
	got, err := tokenStore.Load(ctx, systemID)
	if err != nil || got.AccessToken != want.AccessToken || got.RefreshToken != want.RefreshToken ||
		got.TokenType != want.TokenType || !got.ExpiresAt.Equal(want.ExpiresAt) {
		t.Fatalf("Load() token=%#v error=%v", got, err)
	}
}

func TestP12ConnectorAdminStoreAndWebhookSecretRotation(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	companyID, systemID := uuid.New(), uuid.New()
	t.Setenv("CONNECTOR_SECRET_REF_P12_OLD", "old-signing-secret")
	t.Setenv("CONNECTOR_SECRET_REF_P12_NEW", "new-signing-secret")
	store, err := NewConnectorAdminStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(ctx, admin.ConnectorRegistration{
		System: connectors.ConnectedSystem{
			ID: systemID, TenantID: "tenant-p12", CompanyID: companyID, SourceSystem: "p12-pos",
			SystemType: "POS", Status: connectors.SystemActive, AllowedLedgerIDs: []string{"ledger-p12"},
		},
		SecretRef: "p12/old", ConnectorType: "WEBHOOK", Settings: json.RawMessage(`{}`),
	})
	if err != nil || !created.SecretConfigured {
		t.Fatalf("Create() system=%#v error=%v", created, err)
	}
	checker, err := NewPostgresConnectorChecker(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := checker.CheckSystem(ctx, created); err != nil {
		t.Fatalf("CheckSystem() webhook readiness failed: %v", err)
	}
	graceUntil := time.Now().UTC().Add(time.Minute)
	rotated, err := store.RotateSecret(ctx, "tenant-p12", companyID, systemID, "p12/new", graceUntil)
	if err != nil || rotated.SecretGraceUntil == nil {
		t.Fatalf("RotateSecret() system=%#v error=%v", rotated, err)
	}
	secrets, err := NewPostgresWebhookSecretProvider(pool, EnvSecretRefResolver{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.SecretCandidates(ctx, "p12-pos", []byte(`{"tenant_id":"tenant-other","company_id":"`+companyID.String()+`"}`)); err == nil {
		t.Fatal("webhook secret provider returned a tenant's secret for a different tenant")
	}
	verifier, err := connectors.NewWebhookVerifier(secrets)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	verifier.Now = func() time.Time { return now }
	body, _ := json.Marshal(map[string]string{"tenant_id": "tenant-p12", "company_id": companyID.String()})
	timestamp := now.Unix()
	sign := func(secret string) string {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "."))
		_, _ = mac.Write(body)
		return hex.EncodeToString(mac.Sum(nil))
	}
	message := connectors.RawInboundMessage{
		SourceSystem: "p12-pos", Body: body, Timestamp: strconv.FormatInt(timestamp, 10), Signature: sign("old-signing-secret"),
	}
	if err := verifier.Verify(ctx, message); err != nil {
		t.Fatalf("previous key rejected during grace: %v", err)
	}
	message.Signature = sign("new-signing-secret")
	if err := verifier.Verify(ctx, message); err != nil {
		t.Fatalf("new key rejected: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE connected_systems SET secret_grace_until=NOW()-INTERVAL '1 second' WHERE id=$1`, systemID); err != nil {
		t.Fatal(err)
	}
	message.Signature = sign("old-signing-secret")
	if err := verifier.Verify(ctx, message); !errors.Is(err, connectors.ErrInvalidSignature) {
		t.Fatalf("old key accepted after grace period: %v", err)
	}
	suspended, err := store.SetStatus(ctx, "tenant-p12", companyID, systemID, connectors.SystemSuspended)
	if err != nil || suspended.Status != connectors.SystemSuspended {
		t.Fatalf("SetStatus() system=%#v error=%v", suspended, err)
	}
	if _, err := store.Get(ctx, "tenant-other", companyID, systemID); !errors.Is(err, admin.ErrConnectorSystemNotFound) {
		t.Fatalf("cross-tenant Get() error=%v", err)
	}
}

func TestP12AdminHTTPRoutesPersistAndAuditConnectorLifecycle(t *testing.T) {
	pool := testutil.NewIsolatedIntegrationDB(t)
	ctx := context.Background()
	companyID := uuid.New()
	t.Setenv("CONNECTOR_SECRET_REF_P12_HTTP_REF", "http-old-secret")
	t.Setenv("CONNECTOR_SECRET_REF_P12_HTTP_REF_V2", "http-new-secret")

	connectorStore, err := NewConnectorAdminStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	auditStore, err := orchestrationpostgres.NewAuditStore(pool)
	if err != nil {
		t.Fatal(err)
	}
	checker, err := NewPostgresConnectorChecker(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := security.NewVerifier([]byte("p12-admin-test-signing-key-must-be-long"))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := admin.NewHandler(admin.Dependencies{
		Events: p12AdminEvents{}, Replay: p12AdminReplay{}, Reconciliation: p12AdminReconciliation{},
		Discrepancies: p12AdminDiscrepancies{}, Connectors: connectorStore,
		ConnectorChecker: checker, Audit: auditStore, Verifier: verifier,
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	tokenSecret := []byte("p12-admin-test-signing-key-must-be-long")
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		httpRequest := httptest.NewRequest(method, path, strings.NewReader(body))
		httpRequest.Header.Set("Authorization", "Bearer "+p12AdminToken(t, tokenSecret, companyID))
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httpRequest)
		return response
	}

	create := request(http.MethodPost, "/admin/v1/connectors/systems",
		`{"company_id":"`+companyID.String()+`","source_system":"p12-http","system_type":"POS","allowed_ledger_ids":["ledger-http"],"secret_ref":"p12/http-ref","connector_type":"WEBHOOK","settings":{},"reason":"onboard"}`)
	if create.Code != http.StatusCreated || strings.Contains(create.Body.String(), "p12/http-ref") {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	var system connectors.ConnectedSystem
	if err := json.Unmarshal(create.Body.Bytes(), &system); err != nil {
		t.Fatal(err)
	}
	rotate := request(http.MethodPost, "/admin/v1/connectors/systems/"+system.ID.String()+"/rotate-secret?company_id="+companyID.String(),
		`{"new_secret_ref":"p12/http-ref-v2","reason":"rotate"}`)
	if rotate.Code != http.StatusOK || strings.Contains(rotate.Body.String(), "p12/http-ref-v2") {
		t.Fatalf("rotate status=%d body=%s", rotate.Code, rotate.Body.String())
	}
	for _, action := range []struct {
		path string
		want connectors.SystemStatus
	}{
		{path: "suspend", want: connectors.SystemSuspended},
		{path: "activate", want: connectors.SystemActive},
	} {
		response := request(http.MethodPost,
			"/admin/v1/connectors/systems/"+system.ID.String()+"/"+action.path+"?company_id="+companyID.String(),
			`{"reason":"operator action"}`)
		if response.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", action.path, response.Code, response.Body.String())
		}
		loaded, err := connectorStore.Get(ctx, "tenant-p12", companyID, system.ID)
		if err != nil || loaded.Status != action.want {
			t.Fatalf("%s stored system=%#v error=%v", action.path, loaded, err)
		}
	}
	check := request(http.MethodPost, "/admin/v1/connectors/systems/"+system.ID.String()+"/check?company_id="+companyID.String(), "")
	if check.Code != http.StatusOK {
		t.Fatalf("check status=%d body=%s", check.Code, check.Body.String())
	}
	list := request(http.MethodGet, "/admin/v1/connectors/systems?company_id="+companyID.String(), "")
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), "p12/http-ref") {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}

	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE tenant_id='tenant-p12'`).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 11 {
		t.Fatalf("connector lifecycle audit count=%d, want 11", auditCount)
	}
	var leakedReference bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM audit_records
			WHERE tenant_id='tenant-p12'
			  AND (COALESCE(before_state::text,'') || COALESCE(after_state::text,'') || COALESCE(details::text,'')) LIKE '%http-ref%'
		)`).Scan(&leakedReference); err != nil {
		t.Fatal(err)
	}
	if leakedReference {
		t.Fatal("secret reference leaked to audit records")
	}
}

type p12AdminEvents struct{}

func (p12AdminEvents) ListEvents(context.Context, admin.EventQuery) (admin.EventPage, error) {
	return admin.EventPage{}, nil
}
func (p12AdminEvents) GetEvent(context.Context, string, uuid.UUID, string) (admin.EventSummary, error) {
	return admin.EventSummary{}, admin.ErrConnectorSystemNotFound
}

type p12AdminReplay struct{}

func (p12AdminReplay) Replay(context.Context, string, uuid.UUID, string) error { return nil }

type p12AdminReconciliation struct{}

func (p12AdminReconciliation) Run(_ context.Context, request reconciliation.RunRequest) (reconciliation.Run, error) {
	return reconciliation.Run{ID: request.RunID}, nil
}

type p12AdminDiscrepancies struct{}

func (p12AdminDiscrepancies) ResolveDiscrepancy(context.Context, string, uuid.UUID, uuid.UUID, string, string, string) error {
	return nil
}

func p12AdminToken(t *testing.T, secret []byte, companyID uuid.UUID) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := json.Marshal(map[string]any{
		"sub": "p12-admin-actor", "tenant_id": "tenant-p12", "company_ids": []string{companyID.String()},
		"roles": []security.Role{security.RoleConfigAdmin}, "exp": time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
