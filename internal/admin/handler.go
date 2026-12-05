package admin

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/reconciliation"
	"github.com/osmai4603-collab/accountant_integration/internal/reliability"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

const (
	// DefaultEventPageLimit is applied when the caller omits limit or supplies a
	// value outside the safe range.
	DefaultEventPageLimit = 50
	// MaxEventPageLimit caps how many events a single page may return.
	MaxEventPageLimit = 100

	eventCursorVersion   = 1
	eventCursorMACDomain = "admin.event_cursor.v1"
	maxEventCursorLength = 512
)

// ErrInvalidEventCursor marks an opaque cursor that cannot be decoded safely.
var ErrInvalidEventCursor = errors.New("admin: invalid event cursor")

type EventSummary struct {
	EventID       string    `json:"event_id"`
	EventType     string    `json:"event_type"`
	Status        string    `json:"status"`
	CorrelationID string    `json:"correlation_id"`
	ReceivedAt    time.Time `json:"received_at"`
}

// EventCursor is the keyset boundary for listing events ordered by
// (received_at DESC, event_id DESC).
type EventCursor struct {
	ReceivedAt time.Time
	EventID    string
}

// EventQuery describes a tenant/company-scoped event listing request. Zero
// From/To values mean the bound is unbounded; a nil Cursor requests the first
// page.
type EventQuery struct {
	TenantID  string
	CompanyID uuid.UUID
	Status    string
	From      time.Time
	To        time.Time
	Cursor    *EventCursor
	Limit     int
}

// EventPage is one page of event summaries plus the cursor needed to request
// the following page. NextCursor is nil when this is the last page.
type EventPage struct {
	Events     []EventSummary
	NextCursor *EventCursor
}

type EventStore interface {
	ListEvents(context.Context, EventQuery) (EventPage, error)
	GetEvent(context.Context, string, uuid.UUID, string) (EventSummary, error)
}

type ReplayRunner interface {
	Replay(context.Context, string, uuid.UUID, string) error
}

type ReconciliationRunner interface {
	Run(context.Context, reconciliation.RunRequest) (reconciliation.Run, error)
}

type DiscrepancyResolver interface {
	ResolveDiscrepancy(context.Context, string, uuid.UUID, uuid.UUID, string, string, string) error
}

type Dependencies struct {
	Events               EventStore
	Replay               ReplayRunner
	Reconciliation       ReconciliationRunner
	Discrepancies        DiscrepancyResolver
	UFIS                 UFISAdminStore
	Connectors           ConnectorAdminStore
	ConnectorChecker     ConnectorSystemChecker
	ConnectorSecretGrace time.Duration
	Audit                security.AuditLogStore
	Verifier             *security.Verifier
	// CursorHMACSecret signs and verifies ListEvents pagination cursors.
	// When empty, NewHandler generates an isolated process-local random key.
	CursorHMACSecret []byte
}

type Handler struct {
	deps         Dependencies
	authorizer   security.Authorizer
	tenant       security.TenantGuard
	cursorSecret []byte
}

func NewHandler(deps Dependencies) (*Handler, error) {
	if deps.Events == nil || deps.Replay == nil || deps.Reconciliation == nil || deps.Discrepancies == nil || deps.Audit == nil || deps.Verifier == nil {
		return nil, errors.New("admin: event, replay, reconciliation, discrepancy, audit, and token services are required")
	}
	cursorSecret := bytes.Clone(deps.CursorHMACSecret)
	if len(cursorSecret) == 0 {
		cursorSecret = make([]byte, sha256.Size)
		if _, err := rand.Read(cursorSecret); err != nil {
			return nil, err
		}
	}
	return &Handler{deps: deps, cursorSecret: cursorSecret}, nil
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("GET /admin/v1/events", h.deps.Verifier.Middleware(http.HandlerFunc(h.listEvents)))
	mux.Handle("POST /admin/v1/events/{id}/replay", h.deps.Verifier.Middleware(http.HandlerFunc(h.replay)))
	mux.Handle("POST /admin/v1/reconciliation/runs", h.deps.Verifier.Middleware(http.HandlerFunc(h.createReconciliation)))
	mux.Handle("POST /admin/v1/reconciliation/items/{id}/resolve", h.deps.Verifier.Middleware(http.HandlerFunc(h.resolveDiscrepancy)))
	if h.deps.UFIS != nil {
		registerUFISAdminRoutes(mux, h.deps.Verifier, h)
	}
	if h.deps.Connectors != nil {
		registerConnectorAdminRoutes(mux, h.deps.Verifier, h)
	}
}

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleReadOnlyAudit, security.RoleReplayOperator, security.RoleConfigAdmin); err != nil {
		if !h.auditDenied(w, r, principal, "EVENTS_LISTED", "company") {
			return
		}
		allowed(w, err)
		return
	}
	companyID, ok := h.companyScope(w, r, principal, "EVENTS_LISTED")
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	query := EventQuery{
		TenantID:  principal.TenantID,
		CompanyID: companyID,
		Status:    strings.TrimSpace(r.URL.Query().Get("status")),
		Limit:     NormalizeEventLimit(limit),
	}
	from, err := parseEventTime(r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_TIME_RANGE")
		return
	}
	to, err := parseEventTime(r.URL.Query().Get("to"))
	if err != nil || (!from.IsZero() && !to.IsZero() && !from.Before(to)) {
		writeError(w, http.StatusBadRequest, "INVALID_TIME_RANGE")
		return
	}
	query.From, query.To = from, to
	if rawCursor := strings.TrimSpace(r.URL.Query().Get("cursor")); rawCursor != "" {
		cursor, err := h.decodeSignedEventCursor(principal.TenantID, companyID, rawCursor)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_CURSOR")
			return
		}
		query.Cursor = &cursor
	}
	if !audit(w, r, h.deps.Audit, principal, companyID, "EVENTS_LISTED", "company", companyID.String(), "", map[string]string{"status": query.Status}) {
		return
	}
	page, err := h.deps.Events.ListEvents(r.Context(), query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ADMIN_QUERY_FAILED")
		return
	}
	response := eventListResponse{Events: page.Events}
	if page.NextCursor != nil {
		response.NextCursor = h.encodeSignedEventCursor(principal.TenantID, companyID, *page.NextCursor)
	}
	writeJSON(w, http.StatusOK, response)
}

type eventListResponse struct {
	Events     []EventSummary `json:"events"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

// NormalizeEventLimit preserves the historical API behaviour: non-positive,
// non-numeric, and above-cap values fall back to the default page size.
func NormalizeEventLimit(limit int) int {
	if limit < 1 || limit > MaxEventPageLimit {
		return DefaultEventPageLimit
	}
	return limit
}

// EncodeEventCursor serializes the keyset boundary into an opaque, URL-safe
// token. The encoding is stable but not secret; authorization is always
// re-derived from the request's tenant/company scope.
func EncodeEventCursor(cursor EventCursor) string {
	payload, err := json.Marshal(struct {
		Version    int    `json:"v"`
		ReceivedAt string `json:"received_at"`
		EventID    string `json:"event_id"`
	}{
		Version:    eventCursorVersion,
		ReceivedAt: cursor.ReceivedAt.UTC().Format(time.RFC3339Nano),
		EventID:    cursor.EventID,
	})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(payload)
}

// DecodeEventCursor validates and parses an opaque cursor produced by
// EncodeEventCursor.
func DecodeEventCursor(value string) (EventCursor, error) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxEventCursorLength {
		return EventCursor{}, ErrInvalidEventCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return EventCursor{}, ErrInvalidEventCursor
	}
	var payload struct {
		Version    int    `json:"v"`
		ReceivedAt string `json:"received_at"`
		EventID    string `json:"event_id"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return EventCursor{}, ErrInvalidEventCursor
	}
	receivedAt, err := time.Parse(time.RFC3339Nano, payload.ReceivedAt)
	if err != nil {
		return EventCursor{}, ErrInvalidEventCursor
	}
	if payload.Version != eventCursorVersion || receivedAt.IsZero() || strings.TrimSpace(payload.EventID) == "" {
		return EventCursor{}, ErrInvalidEventCursor
	}
	return EventCursor{ReceivedAt: receivedAt.UTC(), EventID: payload.EventID}, nil
}

// EncodeSignedEventCursor encodes cursor and appends an HMAC-SHA256 signature
// bound to tenantID and companyID.
func EncodeSignedEventCursor(secret []byte, tenantID string, companyID uuid.UUID, cursor EventCursor) string {
	encodedPayload := EncodeEventCursor(cursor)
	if encodedPayload == "" || len(secret) == 0 {
		return ""
	}
	mac := computeEventCursorMAC(secret, tenantID, companyID, encodedPayload)
	return encodedPayload + "." + base64.RawURLEncoding.EncodeToString(mac)
}

// DecodeSignedEventCursor verifies the HMAC-SHA256 signature bound to tenantID
// and companyID in constant time before decoding the cursor payload.
func DecodeSignedEventCursor(secret []byte, tenantID string, companyID uuid.UUID, value string) (EventCursor, error) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxEventCursorLength || len(secret) == 0 {
		return EventCursor{}, ErrInvalidEventCursor
	}
	encodedPayload, encodedMAC, ok := strings.Cut(value, ".")
	if !ok || encodedPayload == "" || encodedMAC == "" {
		return EventCursor{}, ErrInvalidEventCursor
	}
	providedMAC, err := base64.RawURLEncoding.DecodeString(encodedMAC)
	if err != nil || len(providedMAC) != sha256.Size {
		return EventCursor{}, ErrInvalidEventCursor
	}
	expectedMAC := computeEventCursorMAC(secret, tenantID, companyID, encodedPayload)
	if !hmac.Equal(providedMAC, expectedMAC) {
		return EventCursor{}, ErrInvalidEventCursor
	}
	return DecodeEventCursor(encodedPayload)
}

func (h *Handler) encodeSignedEventCursor(tenantID string, companyID uuid.UUID, cursor EventCursor) string {
	return EncodeSignedEventCursor(h.cursorSecret, tenantID, companyID, cursor)
}

func (h *Handler) decodeSignedEventCursor(tenantID string, companyID uuid.UUID, value string) (EventCursor, error) {
	return DecodeSignedEventCursor(h.cursorSecret, tenantID, companyID, value)
}

func computeEventCursorMAC(secret []byte, tenantID string, companyID uuid.UUID, encodedPayload string) []byte {
	mac := hmac.New(sha256.New, secret)
	writeCursorMACField(mac, []byte(eventCursorMACDomain))
	writeCursorMACField(mac, []byte(tenantID))
	writeCursorMACField(mac, companyID[:])
	writeCursorMACField(mac, []byte(encodedPayload))
	return mac.Sum(nil)
}

func writeCursorMACField(w io.Writer, field []byte) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(field)))
	_, _ = w.Write(lenBuf[:])
	_, _ = w.Write(field)
}

func parseEventTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

func (h *Handler) replay(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleReplayOperator); err != nil {
		if !h.auditDenied(w, r, principal, "EVENT_REPLAY_REQUESTED", r.PathValue("id")) {
			return
		}
		allowed(w, err)
		return
	}
	companyID, ok := h.companyScope(w, r, principal, "EVENT_REPLAY_REQUESTED")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Reason) == "" {
		writeError(w, http.StatusBadRequest, "REASON_REQUIRED")
		return
	}
	eventID := strings.TrimSpace(r.PathValue("id"))
	event, err := h.deps.Events.GetEvent(r.Context(), principal.TenantID, companyID, eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "EVENT_NOT_FOUND")
		return
	}
	before, _ := json.Marshal(map[string]string{"status": event.Status})
	if !audit(w, r, h.deps.Audit, principal, companyID, "EVENT_REPLAY_REQUESTED", "event", eventID,
		body.Reason, map[string]string{"event_id": eventID, "status": event.Status}, before, nil) {
		return
	}
	if err := h.deps.Replay.Replay(r.Context(), principal.TenantID, companyID, eventID); err != nil {
		switch {
		case errors.Is(err, reliability.ErrReplayTargetNotFound):
			writeError(w, http.StatusNotFound, "EVENT_NOT_FOUND")
		case errors.Is(err, reliability.ErrReplayNotAllowed), errors.Is(err, reliability.ErrReplayInProgress), errors.Is(err, reliability.ErrReplayUnknownStatus):
			writeError(w, http.StatusConflict, "REPLAY_NOT_AVAILABLE")
		default:
			writeError(w, http.StatusServiceUnavailable, "REPLAY_FAILED")
		}
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"event_id": eventID, "status": "replay_accepted"})
}

func (h *Handler) createReconciliation(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if !h.auditDenied(w, r, principal, "RECONCILIATION_RUN_REQUESTED", "reconciliation_run") {
			return
		}
		allowed(w, err)
		return
	}
	var body struct {
		CompanyID    uuid.UUID                     `json:"company_id"`
		SourceSystem string                        `json:"source_system"`
		LedgerID     string                        `json:"ledger_id"`
		PeriodStart  time.Time                     `json:"period_start"`
		PeriodEnd    time.Time                     `json:"period_end"`
		Currency     string                        `json:"currency"`
		Source       []reconciliation.SourceRecord `json:"source"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := h.tenant.RequireCompany(principal, principal.TenantID, body.CompanyID); err != nil {
		if !h.auditDenied(w, r, principal, "RECONCILIATION_RUN_REQUESTED", body.CompanyID.String()) {
			return
		}
		allowed(w, err)
		return
	}
	runID := uuid.New()
	request := reconciliation.RunRequest{RunID: runID, TenantID: principal.TenantID,
		CompanyID: body.CompanyID, SourceSystem: body.SourceSystem, LedgerID: body.LedgerID,
		PeriodStart: body.PeriodStart, PeriodEnd: body.PeriodEnd, Currency: body.Currency, Source: body.Source}
	if err := request.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_RECONCILIATION_REQUEST")
		return
	}
	if !audit(w, r, h.deps.Audit, principal, body.CompanyID, "RECONCILIATION_RUN_REQUESTED", "reconciliation_run", runID.String(), "",
		map[string]string{"run_id": runID.String(), "result": "requested"}) {
		return
	}
	run, err := h.deps.Reconciliation.Run(r.Context(), request)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "RECONCILIATION_FAILED")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"run_id": run.ID, "source_count": run.SourceCount,
		"integration_count": run.IntegrationCount, "posted_count": run.PostedCount,
		"discrepancies": run.Discrepancies,
	})
}

func (h *Handler) resolveDiscrepancy(w http.ResponseWriter, r *http.Request) {
	principal, ok := principal(w, r)
	if !ok {
		return
	}
	if err := h.authorizer.Require(principal, security.RoleConfigAdmin); err != nil {
		if !h.auditDenied(w, r, principal, "DISCREPANCY_RESOLUTION_REQUESTED", r.PathValue("id")) {
			return
		}
		allowed(w, err)
		return
	}
	companyID, ok := h.companyScope(w, r, principal, "DISCREPANCY_RESOLUTION_REQUESTED")
	if !ok {
		return
	}
	itemID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ITEM_ID")
		return
	}
	var body struct {
		Reason   string `json:"reason"`
		Evidence string `json:"evidence_reference"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := (reconciliation.RunRequest{}).ValidateResolution(principal.ActorID, body.Reason, body.Evidence); err != nil {
		writeError(w, http.StatusBadRequest, "RESOLUTION_EVIDENCE_REQUIRED")
		return
	}
	if !audit(w, r, h.deps.Audit, principal, companyID, "DISCREPANCY_RESOLUTION_REQUESTED", "reconciliation_item", itemID.String(),
		body.Reason, map[string]string{"item_id": itemID.String()}) {
		return
	}
	if err := h.deps.Discrepancies.ResolveDiscrepancy(r.Context(), principal.TenantID, companyID, itemID, principal.ActorID, body.Reason, body.Evidence); err != nil {
		if errors.Is(err, reconciliation.ErrDiscrepancyNotFound) {
			writeError(w, http.StatusNotFound, "DISCREPANCY_NOT_FOUND")
		} else {
			writeError(w, http.StatusServiceUnavailable, "DISCREPANCY_RESOLUTION_FAILED")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"item_id": itemID.String(), "status": "resolved"})
}

func principal(w http.ResponseWriter, r *http.Request) (security.ActorPrincipal, bool) {
	value, ok := security.PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED")
		return security.ActorPrincipal{}, false
	}
	return value, true
}

func (h *Handler) companyScope(w http.ResponseWriter, r *http.Request, principal security.ActorPrincipal, action string) (uuid.UUID, bool) {
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
		return uuid.Nil, false
	}
	if err := h.tenant.RequireCompany(principal, principal.TenantID, companyID); err != nil {
		if !h.auditDenied(w, r, principal, action, companyID.String()) {
			return uuid.Nil, false
		}
		writeError(w, http.StatusForbidden, "FORBIDDEN")
		return uuid.Nil, false
	}
	return companyID, true
}

func (h *Handler) auditDenied(w http.ResponseWriter, r *http.Request, principal security.ActorPrincipal, action, requestedTarget string) bool {
	role := security.Role("unknown")
	if len(principal.Roles) > 0 {
		role = principal.Roles[0]
	}
	targetID := strings.TrimSpace(requestedTarget)
	if targetID == "" || len(targetID) > 120 {
		targetID = "unscoped"
	}
	if err := h.deps.Audit.Append(r.Context(), security.AuditRecord{
		ID: uuid.New(), ActorID: principal.ActorID, ActorRole: role,
		TenantID: principal.TenantID, Action: "AUTHORIZATION_DENIED",
		TargetType: "admin_action", TargetID: action + ":" + targetID,
		Reason: "role or tenant scope denied", CorrelationID: correlationID(r),
		Details: map[string]string{"result": "denied"}, OccurredAt: time.Now().UTC(),
	}); err != nil {
		writeError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE")
		return false
	}
	return true
}

func allowed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, security.ErrForbidden) {
		writeError(w, http.StatusForbidden, "FORBIDDEN")
	} else {
		writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED")
	}
	return false
}

func audit(w http.ResponseWriter, r *http.Request, store security.AuditLogStore, principal security.ActorPrincipal,
	companyID uuid.UUID, action, targetType, targetID, reason string, details map[string]string,
	states ...json.RawMessage) bool {
	var before, after json.RawMessage
	if len(states) > 0 {
		before = states[0]
	}
	if len(states) > 1 {
		after = states[1]
	}
	role := security.Role("unknown")
	if len(principal.Roles) > 0 {
		role = principal.Roles[0]
	}
	reason = security.LogRedactor{}.Redact(strings.TrimSpace(reason))
	if len(reason) > 500 {
		reason = reason[:500]
	}
	record := security.AuditRecord{ID: uuid.New(), ActorID: principal.ActorID, ActorRole: role,
		TenantID: principal.TenantID, CompanyID: &companyID, Action: action,
		TargetType: targetType, TargetID: targetID, Reason: reason,
		CorrelationID: correlationID(r), BeforeState: before, AfterState: after,
		Details: security.SafeAuditDetails(details), OccurredAt: time.Now().UTC()}
	if err := store.Append(r.Context(), record); err != nil {
		writeError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE")
		return false
	}
	return true
}

func correlationID(r *http.Request) string {
	value := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))
	if len(value) > 100 {
		return uuid.NewString()
	}
	for _, char := range value {
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
			return uuid.NewString()
		}
	}
	if value == "" {
		return uuid.NewString()
	}
	return value
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "INVALID_JSON")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
