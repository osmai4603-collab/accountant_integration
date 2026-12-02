package security

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleReadOnlyAudit  Role = "READ_ONLY_AUDIT"
	RoleReplayOperator Role = "REPLAY_OPERATOR"
	RoleConfigAdmin    Role = "CONFIG_ADMIN"
)

var (
	ErrUnauthenticated  = errors.New("security: unauthenticated")
	ErrForbidden        = errors.New("security: forbidden")
	ErrMissingPrincipal = errors.New("security: actor principal missing")
)

type ActorPrincipal struct {
	ActorID    string
	TenantID   string
	CompanyIDs []uuid.UUID
	Roles      []Role
	ExpiresAt  time.Time
}

func (p ActorPrincipal) HasRole(role Role) bool {
	for _, candidate := range p.Roles {
		if candidate == role {
			return true
		}
	}
	return false
}

func (p ActorPrincipal) Validate() error {
	if strings.TrimSpace(p.ActorID) == "" || strings.TrimSpace(p.TenantID) == "" || len(p.CompanyIDs) == 0 || len(p.Roles) == 0 {
		return ErrUnauthenticated
	}
	seenRoles := make(map[Role]bool)
	for _, role := range p.Roles {
		if role != RoleReadOnlyAudit && role != RoleReplayOperator && role != RoleConfigAdmin {
			return ErrUnauthenticated
		}
		if seenRoles[role] {
			return ErrUnauthenticated
		}
		seenRoles[role] = true
	}
	if (seenRoles[RoleReadOnlyAudit] && (seenRoles[RoleReplayOperator] || seenRoles[RoleConfigAdmin])) ||
		(seenRoles[RoleReplayOperator] && seenRoles[RoleConfigAdmin]) {
		return fmt.Errorf("%w: conflicting administrative roles violate separation of duties", ErrForbidden)
	}
	for _, id := range p.CompanyIDs {
		if id == uuid.Nil {
			return ErrUnauthenticated
		}
	}
	return nil
}

type tokenClaims struct {
	Subject    string   `json:"sub"`
	TenantID   string   `json:"tenant_id"`
	CompanyIDs []string `json:"company_ids"`
	Roles      []Role   `json:"roles"`
	ExpiresAt  int64    `json:"exp"`
}

type tokenHeader struct {
	Algorithm string `json:"alg"`
	Type      string `json:"typ"`
}

type Verifier struct {
	secret []byte
	now    func() time.Time
}

func NewVerifier(secret []byte) (*Verifier, error) {
	if len(secret) < 32 {
		return nil, errors.New("security: admin token HMAC secret must contain at least 32 bytes")
	}
	return &Verifier{secret: append([]byte(nil), secret...), now: time.Now}, nil
}

func (v *Verifier) clock() time.Time {
	if v == nil || v.now == nil {
		return time.Now()
	}
	return v.now()
}

func (v *Verifier) Verify(token string) (ActorPrincipal, error) {
	if v == nil || len(v.secret) < 32 {
		return ActorPrincipal{}, ErrUnauthenticated
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ActorPrincipal{}, ErrUnauthenticated
	}
	signed := parts[0] + "." + parts[1]
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return ActorPrincipal{}, ErrUnauthenticated
	}
	mac := hmac.New(sha256.New, v.secret)
	_, _ = mac.Write([]byte(signed))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return ActorPrincipal{}, ErrUnauthenticated
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return ActorPrincipal{}, ErrUnauthenticated
	}
	var header tokenHeader
	if json.Unmarshal(headerJSON, &header) != nil || header.Algorithm != "HS256" || header.Type != "JWT" {
		return ActorPrincipal{}, ErrUnauthenticated
	}
	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ActorPrincipal{}, ErrUnauthenticated
	}
	var claims tokenClaims
	if json.Unmarshal(claimsJSON, &claims) != nil || claims.ExpiresAt <= v.clock().Unix() {
		return ActorPrincipal{}, ErrUnauthenticated
	}
	principal := ActorPrincipal{ActorID: claims.Subject, TenantID: claims.TenantID, Roles: claims.Roles,
		ExpiresAt: time.Unix(claims.ExpiresAt, 0).UTC()}
	for _, raw := range claims.CompanyIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			return ActorPrincipal{}, ErrUnauthenticated
		}
		principal.CompanyIDs = append(principal.CompanyIDs, id)
	}
	if err := principal.Validate(); err != nil {
		return ActorPrincipal{}, err
	}
	return principal, nil
}

func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(value, "Bearer ") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		principal, err := v.Verify(strings.TrimSpace(strings.TrimPrefix(value, "Bearer ")))
		if err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, ErrForbidden) {
				status = http.StatusForbidden
			}
			http.Error(w, "unauthorized", status)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), principal)))
	})
}

type contextKey struct{}

func WithPrincipal(ctx context.Context, principal ActorPrincipal) context.Context {
	return context.WithValue(ctx, contextKey{}, principal)
}

func PrincipalFromContext(ctx context.Context) (ActorPrincipal, bool) {
	principal, ok := ctx.Value(contextKey{}).(ActorPrincipal)
	return principal, ok
}

type Authorizer struct{}

func (Authorizer) Require(principal ActorPrincipal, roles ...Role) error {
	if err := principal.Validate(); err != nil {
		return err
	}
	for _, allowed := range roles {
		if principal.HasRole(allowed) {
			return nil
		}
	}
	return ErrForbidden
}

type TenantGuard struct{}

func (TenantGuard) RequireCompany(principal ActorPrincipal, tenantID string, companyID uuid.UUID) error {
	if err := principal.Validate(); err != nil {
		return err
	}
	if tenantID != principal.TenantID {
		return ErrForbidden
	}
	for _, allowed := range principal.CompanyIDs {
		if companyID == allowed {
			return nil
		}
	}
	return ErrForbidden
}
