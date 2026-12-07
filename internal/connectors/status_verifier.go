package connectors

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ScopedSecretProvider resolves HMAC secret candidates bound to a specific
// tenant/company connector scope. Status authentication must use this scoped
// lookup and must never fall back to source-system-wide credentials.
type ScopedSecretProvider interface {
	StatusSecretCandidates(ctx context.Context, sourceSystem, tenantID string, companyID uuid.UUID) ([]SecretCandidate, error)
}

// StatusAuthRequest carries the authenticated fields of a status query.
// The signature is verified over timestamp + "." + CanonicalStatusPayload.
type StatusAuthRequest struct {
	Method       string
	SourceSystem string
	EventID      string
	TenantID     string
	CompanyID    uuid.UUID
	Timestamp    string
	Signature    string
}

// StatusVerifier verifies signed status queries for connector-scoped event lookups.
type StatusVerifier struct {
	Secrets   SecretProvider
	Tolerance time.Duration
	Now       func() time.Time
}

func NewStatusVerifier(secrets SecretProvider) (*StatusVerifier, error) {
	if secrets == nil {
		return nil, errors.New("webhook: secret provider is required")
	}
	return &StatusVerifier{Secrets: secrets, Tolerance: DefaultTolerance, Now: time.Now}, nil
}

func (v *StatusVerifier) Verify(ctx context.Context, req StatusAuthRequest) error {
	if v == nil || v.Secrets == nil {
		return errors.New("webhook: status verifier is not configured")
	}
	timestamp := strings.TrimSpace(req.Timestamp)
	signature := strings.TrimSpace(req.Signature)
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrInvalidTimestamp
	}
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	tolerance := v.Tolerance
	if tolerance <= 0 {
		tolerance = DefaultTolerance
	}
	current := now().UTC()
	stamp := time.Unix(seconds, 0)
	if delta := current.Sub(stamp); delta > tolerance || delta < -tolerance {
		return ErrStaleTimestamp
	}
	if after, ok := strings.CutPrefix(signature, "sha256="); ok {
		signature = after
	}
	provided, err := hex.DecodeString(signature)
	if err != nil || len(provided) != sha256.Size {
		return ErrInvalidSignature
	}
	if strings.TrimSpace(req.SourceSystem) == "" || strings.TrimSpace(req.EventID) == "" ||
		strings.TrimSpace(req.TenantID) == "" || req.CompanyID == uuid.Nil {
		return ErrInvalidSignature
	}
	canonical := CanonicalStatusPayload(req.Method, req.SourceSystem, req.EventID, req.TenantID, req.CompanyID.String())
	candidates, err := statusSecretCandidates(ctx, v.Secrets, req.SourceSystem, req.TenantID, req.CompanyID)
	if err != nil {
		return err
	}
	valid := 0
	for _, candidate := range candidates {
		valid |= verifyHMAC(candidate.Current, timestamp, canonical, provided)
		if len(candidate.Previous) > 0 && current.Before(candidate.GraceUntil) {
			valid |= verifyHMAC(candidate.Previous, timestamp, canonical, provided)
		}
	}
	if valid != 1 {
		return ErrInvalidSignature
	}
	return nil
}

func statusSecretCandidates(ctx context.Context, secrets SecretProvider, sourceSystem, tenantID string, companyID uuid.UUID) ([]SecretCandidate, error) {
	scoped, ok := secrets.(ScopedSecretProvider)
	if !ok {
		// Status queries must never fall back to source-system-wide credentials: the
		// secret must be bound to this exact active tenant/company connector record.
		return nil, ErrUnknownConnector
	}
	candidates, err := scoped.StatusSecretCandidates(ctx, sourceSystem, tenantID, companyID)
	if err != nil {
		return nil, fmt.Errorf("webhook: resolve status secret: %w", err)
	}
	return candidates, nil
}

// CanonicalStatusPayload builds the deterministic payload bound to an exact
// scoped status query: "<METHOD>\n<v1-path>\ntenant_id=<tenant>&company_id=<company>".
func CanonicalStatusPayload(method, sourceSystem, eventID, tenantID, companyID string) []byte {
	return []byte(strings.ToUpper(strings.TrimSpace(method)) + "\n" +
		"/v1/inbound/" + sourceSystem + "/events/" + eventID + "\n" +
		"tenant_id=" + tenantID + "&company_id=" + companyID)
}
