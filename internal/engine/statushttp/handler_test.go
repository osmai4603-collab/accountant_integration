package statushttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

const testStatusToken = "01234567890123456789012345678901"

type fakeStatusReader struct {
	result port.EngineResult
	err    error
	query  struct {
		companyID  uuid.UUID
		source     string
		idempotKey string
	}
}

func (r *fakeStatusReader) GetStatus(_ context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (port.EngineResult, error) {
	r.query.companyID = companyID
	r.query.source = sourceSystem
	r.query.idempotKey = idempotencyKey
	return r.result, r.err
}

func TestHandlerRequiresBearerToken(t *testing.T) {
	reader := &fakeStatusReader{result: port.EngineResult{Status: port.StatusPosted}}
	handler, err := NewHandler(reader, testStatusToken)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/internal/v1/engine/events/status?company_id="+uuid.NewString()+"&idempotency_key=k", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d; want 401", response.Code)
	}
	if reader.query.idempotKey != "" {
		t.Fatal("handler queried the reader without authentication")
	}
}

func TestHandlerReturnsStatusProjection(t *testing.T) {
	companyID := uuid.New()
	reader := &fakeStatusReader{result: port.EngineResult{
		Status:       port.StatusRetryableFailure,
		FailureClass: "transient",
		FailureCode:  "E_RATE",
		Message:      "try later",
	}}
	handler, err := NewHandler(reader, testStatusToken)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet,
		"/internal/v1/engine/events/status?company_id="+companyID.String()+
			"&source_system=pos&idempotency_key=idem-1", nil)
	request.Header.Set("Authorization", "Bearer "+testStatusToken)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s; want 200", response.Code, response.Body.String())
	}
	if reader.query.companyID != companyID || reader.query.source != "pos" || reader.query.idempotKey != "idem-1" {
		t.Fatalf("reader query = %+v", reader.query)
	}
	var payload struct {
		Status       port.SubmissionStatus `json:"status"`
		FailureClass string                `json:"failure_class"`
		FailureCode  string                `json:"failure_code"`
		Message      string                `json:"message"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Status != port.StatusRetryableFailure || payload.FailureClass != "transient" ||
		payload.FailureCode != "E_RATE" || payload.Message != "try later" {
		t.Fatalf("response payload = %+v", payload)
	}
}

func TestHandlerMapsNotFound(t *testing.T) {
	reader := &fakeStatusReader{err: port.ErrStatusNotFound}
	handler, err := NewHandler(reader, testStatusToken)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet,
		"/internal/v1/engine/events/status?company_id="+uuid.NewString()+"&idempotency_key=k", nil)
	request.Header.Set("Authorization", "Bearer "+testStatusToken)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d; want 404", response.Code)
	}
}

func TestHandlerRejectsInvalidRequests(t *testing.T) {
	reader := &fakeStatusReader{err: errors.New("must not be called")}
	handler, err := NewHandler(reader, testStatusToken)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	cases := []struct {
		name   string
		method string
		target string
		auth   bool
		want   int
	}{
		{name: "method", method: http.MethodPost, target: "/", auth: true, want: http.StatusMethodNotAllowed},
		{name: "company", method: http.MethodGet, target: "/?idempotency_key=k", auth: true, want: http.StatusBadRequest},
		{name: "idempotency", method: http.MethodGet, target: "/?company_id=" + uuid.NewString(), auth: true, want: http.StatusBadRequest},
		{name: "wrong token", method: http.MethodGet, target: "/?company_id=" + uuid.NewString() + "&idempotency_key=k", want: http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.target, nil)
			if tc.auth {
				request.Header.Set("Authorization", "Bearer "+testStatusToken)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status = %d; want %d", response.Code, tc.want)
			}
		})
	}
}
