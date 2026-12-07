package connectors

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

type scopedTestSecrets struct {
	secret     []byte
	previous   []byte
	graceUntil time.Time
	err        error
}

func (s scopedTestSecrets) Secret(context.Context, string) ([]byte, error) {
	return s.secret, s.err
}

func (s scopedTestSecrets) StatusSecretCandidates(context.Context, string, string, uuid.UUID) ([]SecretCandidate, error) {
	if s.err != nil {
		return nil, s.err
	}
	return []SecretCandidate{{Current: s.secret, Previous: s.previous, GraceUntil: s.graceUntil}}, nil
}

func signStatus(secret []byte, now time.Time, method, sourceSystem, eventID, tenantID, companyID string) (string, string) {
	ts := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(CanonicalStatusPayload(method, sourceSystem, eventID, tenantID, companyID))
	return ts, hex.EncodeToString(mac.Sum(nil))
}

func TestStatusVerifierAcceptsValidSignature(t *testing.T) {
	secret := []byte("status-secret")
	companyID := uuid.New()
	now := time.Now().UTC()
	verifier, err := NewStatusVerifier(scopedTestSecrets{secret: secret})
	if err != nil {
		t.Fatal(err)
	}
	verifier.Now = func() time.Time { return now }
	ts, sig := signStatus(secret, now, "GET", "pos", "evt-1", "tenant-a", companyID.String())
	if err := verifier.Verify(context.Background(), StatusAuthRequest{
		Method: "GET", SourceSystem: "pos", EventID: "evt-1", TenantID: "tenant-a", CompanyID: companyID,
		Timestamp: ts, Signature: sig,
	}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

func TestStatusVerifierRejectsInvalidSignature(t *testing.T) {
	secret := []byte("status-secret")
	companyID := uuid.New()
	now := time.Now().UTC()
	verifier, _ := NewStatusVerifier(scopedTestSecrets{secret: secret})
	verifier.Now = func() time.Time { return now }
	err := verifier.Verify(context.Background(), StatusAuthRequest{
		Method: "GET", SourceSystem: "pos", EventID: "evt-1", TenantID: "tenant-a", CompanyID: companyID,
		Timestamp: strconv.FormatInt(now.Unix(), 10), Signature: "deadbeef",
	})
	if err != ErrInvalidSignature {
		t.Fatalf("err=%v want ErrInvalidSignature", err)
	}
}

func TestStatusVerifierRejectsStaleTimestamp(t *testing.T) {
	secret := []byte("status-secret")
	companyID := uuid.New()
	now := time.Now().UTC()
	verifier, _ := NewStatusVerifier(scopedTestSecrets{secret: secret})
	verifier.Now = func() time.Time { return now }
	old := now.Add(-10 * time.Minute)
	ts, sig := signStatus(secret, old, "GET", "pos", "evt-1", "tenant-a", companyID.String())
	err := verifier.Verify(context.Background(), StatusAuthRequest{
		Method: "GET", SourceSystem: "pos", EventID: "evt-1", TenantID: "tenant-a", CompanyID: companyID,
		Timestamp: ts, Signature: sig,
	})
	if err != ErrStaleTimestamp {
		t.Fatalf("err=%v want ErrStaleTimestamp", err)
	}
}

func TestStatusVerifierRejectsUnscopedProvider(t *testing.T) {
	companyID := uuid.New()
	now := time.Now().UTC()
	verifier, _ := NewStatusVerifier(SecretProviderFunc(func(context.Context, string) ([]byte, error) {
		return []byte("wide-secret"), nil
	}))
	verifier.Now = func() time.Time { return now }
	ts, sig := signStatus([]byte("wide-secret"), now, "GET", "pos", "evt-1", "tenant-a", companyID.String())
	err := verifier.Verify(context.Background(), StatusAuthRequest{
		Method: "GET", SourceSystem: "pos", EventID: "evt-1", TenantID: "tenant-a", CompanyID: companyID,
		Timestamp: ts, Signature: sig,
	})
	if err != ErrUnknownConnector {
		t.Fatalf("err=%v want ErrUnknownConnector", err)
	}
}

func TestStatusVerifierAcceptsPreviousKeyDuringGrace(t *testing.T) {
	current := []byte("current")
	previous := []byte("previous")
	companyID := uuid.New()
	now := time.Now().UTC()
	verifier, _ := NewStatusVerifier(scopedTestSecrets{secret: current, previous: previous, graceUntil: now.Add(time.Minute)})
	verifier.Now = func() time.Time { return now }
	ts, sig := signStatus(previous, now, "GET", "pos", "evt-1", "tenant-a", companyID.String())
	if err := verifier.Verify(context.Background(), StatusAuthRequest{
		Method: "GET", SourceSystem: "pos", EventID: "evt-1", TenantID: "tenant-a", CompanyID: companyID,
		Timestamp: ts, Signature: sig,
	}); err != nil {
		t.Fatalf("verify during grace: %v", err)
	}

	verifier.Secrets = scopedTestSecrets{secret: current, previous: previous, graceUntil: now.Add(-time.Second)}
	if err := verifier.Verify(context.Background(), StatusAuthRequest{
		Method: "GET", SourceSystem: "pos", EventID: "evt-1", TenantID: "tenant-a", CompanyID: companyID,
		Timestamp: ts, Signature: sig,
	}); err != ErrInvalidSignature {
		t.Fatalf("err=%v want ErrInvalidSignature after grace", err)
	}
}

func TestStatusVerifierBindsScope(t *testing.T) {
	secret := []byte("status-secret")
	companyID := uuid.New()
	otherCompany := uuid.New()
	now := time.Now().UTC()
	verifier, _ := NewStatusVerifier(scopedTestSecrets{secret: secret})
	verifier.Now = func() time.Time { return now }
	ts, sig := signStatus(secret, now, "GET", "pos", "evt-1", "tenant-a", companyID.String())
	err := verifier.Verify(context.Background(), StatusAuthRequest{
		Method: "GET", SourceSystem: "pos", EventID: "evt-1", TenantID: "tenant-a", CompanyID: otherCompany,
		Timestamp: ts, Signature: sig,
	})
	if err != ErrInvalidSignature {
		t.Fatalf("err=%v want ErrInvalidSignature for tampered scope", err)
	}
}
