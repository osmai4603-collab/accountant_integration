package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/connectors"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/ingestion"
)

type statusStoreFunc func(context.Context, ingestion.StatusQuery) (ingestion.StatusResult, error)

func (f statusStoreFunc) LookupStatus(ctx context.Context, q ingestion.StatusQuery) (ingestion.StatusResult, error) {
	return f(ctx, q)
}

type scopedStatusSecrets struct {
	secret     []byte
	previous   []byte
	graceUntil time.Time
	err        error
}

func (s scopedStatusSecrets) Secret(context.Context, string) ([]byte, error) {
	return s.secret, s.err
}

func (s scopedStatusSecrets) StatusSecretCandidates(context.Context, string, string, uuid.UUID) ([]connectors.SecretCandidate, error) {
	if s.err != nil {
		return nil, s.err
	}
	return []connectors.SecretCandidate{{Current: s.secret, Previous: s.previous, GraceUntil: s.graceUntil}}, nil
}

func signStatusRequest(t *testing.T, secret []byte, now time.Time, method, sourceSystem, eventID, tenantID, companyID string) (timestamp, signature string) {
	t.Helper()
	timestamp = strconv.FormatInt(now.Unix(), 10)
	canonical := connectors.CanonicalStatusPayload(method, sourceSystem, eventID, tenantID, companyID)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(timestamp + "."))
	_, _ = mac.Write(canonical)
	signature = hex.EncodeToString(mac.Sum(nil))
	return
}

func TestStatusHandlerReturnsPostedStatusForAuthenticatedConnector(t *testing.T) {
	secret := []byte("status-secret")
	companyID := uuid.New()
	eventID := "evt-123"
	store := statusStoreFunc(func(_ context.Context, q ingestion.StatusQuery) (ingestion.StatusResult, error) {
		if q.TenantID != "tenant-a" || q.CompanyID != companyID || q.SourceSystem != "pos" || q.EventID != eventID {
			t.Fatalf("unexpected query: %#v", q)
		}
		return ingestion.StatusResult{
			EventID: eventID, Status: contracts.StatusPosted, CorrelationID: "corr-1", PostedEntryID: "entry-1",
		}, nil
	})
	svc, err := ingestion.NewStatusService(store)
	if err != nil {
		t.Fatal(err)
	}
	realNow := time.Now().UTC()
	ts, sig := signStatusRequest(t, secret, realNow, http.MethodGet, "pos", eventID, "tenant-a", companyID.String())
	secrets := scopedStatusSecrets{secret: secret}
	mux := http.NewServeMux()
	mux.Handle("GET /v1/inbound/{connector}/events/{event_id}", statusHandler(svc, secrets))
	handler := http.Handler(mux)

	req := httptest.NewRequest(http.MethodGet, "/v1/inbound/pos/events/"+eventID+"?tenant_id=tenant-a&company_id="+companyID.String(), nil)
	req.Header.Set(connectors.DefaultTimestampHeader, ts)
	req.Header.Set(connectors.DefaultSignatureHeader, sig)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got ingestion.StatusResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	if got.Status != contracts.StatusPosted || got.PostedEntryID != "entry-1" || got.CorrelationID != "corr-1" {
		t.Fatalf("unexpected response: %#v", got)
	}
}

func TestStatusHandlerSignatureBindsConnectorEventAndScope(t *testing.T) {
	secret := []byte("status-secret")
	companyID, otherCompanyID := uuid.New(), uuid.New()
	eventID := "evt-signed"
	calls := 0
	svc, _ := ingestion.NewStatusService(statusStoreFunc(func(context.Context, ingestion.StatusQuery) (ingestion.StatusResult, error) {
		calls++
		return ingestion.StatusResult{}, ingestion.ErrStatusNotFound
	}))
	mux := http.NewServeMux()
	mux.Handle("GET /v1/inbound/{connector}/events/{event_id}", statusHandler(svc, scopedStatusSecrets{secret: secret}))
	ts, sig := signStatusRequest(t, secret, time.Now().UTC(), http.MethodGet, "pos", eventID, "tenant-a", companyID.String())

	tamperedRequests := []string{
		"/v1/inbound/other/events/" + eventID + "?tenant_id=tenant-a&company_id=" + companyID.String(),
		"/v1/inbound/pos/events/other-event?tenant_id=tenant-a&company_id=" + companyID.String(),
		"/v1/inbound/pos/events/" + eventID + "?tenant_id=tenant-b&company_id=" + companyID.String(),
		"/v1/inbound/pos/events/" + eventID + "?tenant_id=tenant-a&company_id=" + otherCompanyID.String(),
	}
	for _, target := range tamperedRequests {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set(connectors.DefaultTimestampHeader, ts)
		req.Header.Set(connectors.DefaultSignatureHeader, sig)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s status=%d body=%s, want 401", target, rec.Code, rec.Body.String())
		}
	}
	if calls != 0 {
		t.Fatalf("store called %d times for tampered signed scope", calls)
	}
}

func TestStatusHandlerRejectsInvalidSignature(t *testing.T) {
	secret := []byte("status-secret")
	companyID := uuid.New()
	eventID := "evt-123"
	called := false
	store := statusStoreFunc(func(context.Context, ingestion.StatusQuery) (ingestion.StatusResult, error) {
		called = true
		return ingestion.StatusResult{}, nil
	})
	svc, _ := ingestion.NewStatusService(store)
	secrets := scopedStatusSecrets{secret: secret}
	handler := statusHandler(svc, secrets)

	req := httptest.NewRequest(http.MethodGet, "/v1/inbound/pos/events/"+eventID+"?tenant_id=tenant-a&company_id="+companyID.String(), nil)
	req.SetPathValue("connector", "pos")
	req.SetPathValue("event_id", eventID)
	req.Header.Set(connectors.DefaultTimestampHeader, strconv.FormatInt(time.Now().UTC().Unix(), 10))
	req.Header.Set(connectors.DefaultSignatureHeader, "deadbeef")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("store should not be called on invalid signature")
	}
}

func TestStatusHandlerAcceptsPreviousKeyOnlyDuringGrace(t *testing.T) {
	currentSecret := []byte("current-status-secret")
	previousSecret := []byte("previous-status-secret")
	companyID := uuid.New()
	store := statusStoreFunc(func(_ context.Context, q ingestion.StatusQuery) (ingestion.StatusResult, error) {
		return ingestion.StatusResult{
			EventID: q.EventID, Status: contracts.StatusAccepted, CorrelationID: "corr-rotation",
		}, nil
	})
	svc, _ := ingestion.NewStatusService(store)
	now := time.Now().UTC()
	handler := statusHandler(svc, scopedStatusSecrets{
		secret: currentSecret, previous: previousSecret, graceUntil: now.Add(time.Minute),
	})
	ts, sig := signStatusRequest(t, previousSecret, now, http.MethodGet, "pos", "evt-rotation", "tenant-a", companyID.String())
	req := httptest.NewRequest(http.MethodGet, "/v1/inbound/pos/events/evt-rotation?tenant_id=tenant-a&company_id="+companyID.String(), nil)
	req.SetPathValue("connector", "pos")
	req.SetPathValue("event_id", "evt-rotation")
	req.Header.Set(connectors.DefaultTimestampHeader, ts)
	req.Header.Set(connectors.DefaultSignatureHeader, sig)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("previous key rejected during grace: status=%d body=%s", rec.Code, rec.Body.String())
	}

	handler = statusHandler(svc, scopedStatusSecrets{
		secret: currentSecret, previous: previousSecret, graceUntil: now.Add(-time.Second),
	})
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("previous key accepted after grace: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStatusHandlerHidesCrossConnectorEventAsNotFound(t *testing.T) {
	secret := []byte("status-secret")
	companyID := uuid.New()
	eventID := "evt-other"
	store := statusStoreFunc(func(context.Context, ingestion.StatusQuery) (ingestion.StatusResult, error) {
		return ingestion.StatusResult{}, ingestion.ErrStatusNotFound
	})
	svc, _ := ingestion.NewStatusService(store)
	secrets := scopedStatusSecrets{secret: secret}
	handler := statusHandler(svc, secrets)

	realNow := time.Now().UTC()
	ts, sig := signStatusRequest(t, secret, realNow, http.MethodGet, "pos", eventID, "tenant-a", companyID.String())
	req := httptest.NewRequest(http.MethodGet, "/v1/inbound/pos/events/"+eventID+"?tenant_id=tenant-a&company_id="+companyID.String(), nil)
	req.SetPathValue("connector", "pos")
	req.SetPathValue("event_id", eventID)
	req.Header.Set(connectors.DefaultTimestampHeader, ts)
	req.Header.Set(connectors.DefaultSignatureHeader, sig)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStatusHandlerDoesNotExposePostedEntryForSubmitted(t *testing.T) {
	secret := []byte("status-secret")
	companyID := uuid.New()
	eventID := "evt-submitted"
	store := statusStoreFunc(func(context.Context, ingestion.StatusQuery) (ingestion.StatusResult, error) {
		// Simulate a defensive store bug; service must still scrub.
		return ingestion.StatusResult{EventID: eventID, Status: contracts.StatusSubmitted, CorrelationID: "corr", PostedEntryID: "leak"}, nil
	})
	svc, _ := ingestion.NewStatusService(store)
	secrets := scopedStatusSecrets{secret: secret}
	handler := statusHandler(svc, secrets)

	realNow := time.Now().UTC()
	ts, sig := signStatusRequest(t, secret, realNow, http.MethodGet, "pos", eventID, "tenant-a", companyID.String())
	req := httptest.NewRequest(http.MethodGet, "/v1/inbound/pos/events/"+eventID+"?tenant_id=tenant-a&company_id="+companyID.String(), nil)
	req.SetPathValue("connector", "pos")
	req.SetPathValue("event_id", eventID)
	req.Header.Set(connectors.DefaultTimestampHeader, ts)
	req.Header.Set(connectors.DefaultSignatureHeader, sig)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if _, exists := got["posted_entry_id"]; exists {
		t.Fatalf("posted_entry_id should be omitted for non-POSTED: %v", got)
	}
	if got["status"] != string(contracts.StatusSubmitted) {
		t.Fatalf("status=%v", got["status"])
	}
}

func TestStatusHandlerRejectsMissingScope(t *testing.T) {
	secret := []byte("status-secret")
	svc, _ := ingestion.NewStatusService(statusStoreFunc(func(context.Context, ingestion.StatusQuery) (ingestion.StatusResult, error) {
		t.Fatal("should not be called")
		return ingestion.StatusResult{}, nil
	}))
	secrets := scopedStatusSecrets{secret: secret}
	handler := statusHandler(svc, secrets)

	req := httptest.NewRequest(http.MethodGet, "/v1/inbound/pos/events/evt-1?tenant_id=tenant-a", nil) // missing company_id
	req.SetPathValue("connector", "pos")
	req.SetPathValue("event_id", "evt-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStatusHandlerHidesUnboundConnectorScope(t *testing.T) {
	secret := []byte("unbound-secret")
	companyID := uuid.New()
	svc, _ := ingestion.NewStatusService(statusStoreFunc(func(context.Context, ingestion.StatusQuery) (ingestion.StatusResult, error) {
		t.Fatal("store should not be called for an unbound connector scope")
		return ingestion.StatusResult{}, nil
	}))
	handler := statusHandler(svc, scopedStatusSecrets{err: connectors.ErrUnknownConnector})
	req := httptest.NewRequest(http.MethodGet, "/v1/inbound/pos/events/evt-1?tenant_id=tenant-a&company_id="+companyID.String(), nil)
	req.SetPathValue("connector", "pos")
	req.SetPathValue("event_id", "evt-1")
	ts, sig := signStatusRequest(t, secret, time.Now().UTC(), http.MethodGet, "pos", "evt-1", "tenant-a", companyID.String())
	req.Header.Set(connectors.DefaultTimestampHeader, ts)
	req.Header.Set(connectors.DefaultSignatureHeader, sig)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s, want 404", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "{\"error\":\"event not found\"}\n" {
		t.Fatalf("unbound scope response differs from missing event response: %s", rec.Body.String())
	}
}

func TestStatusHandlerDoesNotUseUnscopedSecretFallback(t *testing.T) {
	secret := []byte("unscoped-secret")
	companyID := uuid.New()
	svc, _ := ingestion.NewStatusService(statusStoreFunc(func(context.Context, ingestion.StatusQuery) (ingestion.StatusResult, error) {
		t.Fatal("store should not be called when provider lacks scoped lookup")
		return ingestion.StatusResult{}, nil
	}))
	// A generic SecretProvider can authenticate POST ingestion, but cannot prove
	// that this secret is bound to the requested tenant/company.
	secrets := connectors.SecretProviderFunc(func(context.Context, string) ([]byte, error) { return secret, nil })
	handler := statusHandler(svc, secrets)
	ts, sig := signStatusRequest(t, secret, time.Now().UTC(), http.MethodGet, "pos", "evt-1", "tenant-a", companyID.String())
	req := httptest.NewRequest(http.MethodGet, "/v1/inbound/pos/events/evt-1?tenant_id=tenant-a&company_id="+companyID.String(), nil)
	req.SetPathValue("connector", "pos")
	req.SetPathValue("event_id", "evt-1")
	req.Header.Set(connectors.DefaultTimestampHeader, ts)
	req.Header.Set(connectors.DefaultSignatureHeader, sig)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s, want 404", rec.Code, rec.Body.String())
	}
}
