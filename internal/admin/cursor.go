package admin

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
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

// EventCursor is the keyset boundary for listing events ordered by
// (received_at DESC, event_id DESC).
type EventCursor struct {
	ReceivedAt time.Time
	EventID    string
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
