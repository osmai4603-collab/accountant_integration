package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAuthorizerEnforcesFunctionRolesAndSoD(t *testing.T) {
	company := uuid.New()
	viewer := ActorPrincipal{ActorID: "auditor", TenantID: "tenant-a", CompanyIDs: []uuid.UUID{company}, Roles: []Role{RoleReadOnlyAudit}}
	authorizer := Authorizer{}
	if err := authorizer.Require(viewer, RoleReadOnlyAudit); err != nil {
		t.Fatalf("viewer read role rejected: %v", err)
	}
	if err := authorizer.Require(viewer, RoleReplayOperator); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer replay role error = %v, want forbidden", err)
	}
	conflict := viewer
	conflict.Roles = []Role{RoleReadOnlyAudit, RoleReplayOperator}
	if err := authorizer.Require(conflict, RoleReplayOperator); !errors.Is(err, ErrForbidden) {
		t.Fatalf("conflicting roles error = %v, want forbidden", err)
	}
}

func TestTenantGuardPreventsCrossTenantAndCrossCompanyAccess(t *testing.T) {
	company := uuid.New()
	principal := ActorPrincipal{ActorID: "operator", TenantID: "tenant-a", CompanyIDs: []uuid.UUID{company}, Roles: []Role{RoleReplayOperator}}
	guard := TenantGuard{}
	if err := guard.RequireCompany(principal, "tenant-a", company); err != nil {
		t.Fatalf("authorized scope rejected: %v", err)
	}
	if err := guard.RequireCompany(principal, "tenant-b", company); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-tenant scope error = %v", err)
	}
	if err := guard.RequireCompany(principal, "tenant-a", uuid.New()); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-company scope error = %v", err)
	}
}

func TestLogRedactorMasksSensitiveValuesAndLineBreaks(t *testing.T) {
	got := (LogRedactor{}).Redact("token=abc123 email=person@example.com\r\nforged=true")
	if containsAny(got, "abc123", "person@example.com", "\r", "\n") {
		t.Fatalf("sensitive or injectable log content remained: %q", got)
	}
}

func TestVerifierRejectsExpiredPrincipal(t *testing.T) {
	secret := []byte("01234567890123456789012345678901")
	verifier, err := NewVerifier(secret)
	if err != nil {
		t.Fatal(err)
	}
	verifier.now = func() time.Time { return time.Unix(100, 0) }
	claims, _ := json.Marshal(tokenClaims{Subject: "actor", TenantID: "tenant", CompanyIDs: []string{uuid.NewString()}, Roles: []Role{RoleReadOnlyAudit}, ExpiresAt: 99})
	header, _ := json.Marshal(tokenHeader{Algorithm: "HS256", Type: "JWT"})
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(unsigned))
	token := unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if _, err := verifier.Verify(token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expired token error = %v, want unauthenticated", err)
	}
}

func containsAny(value string, parts ...string) bool {
	for _, part := range parts {
		if strings.Contains(value, part) {
			return true
		}
	}
	return false
}
