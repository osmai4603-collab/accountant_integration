package statusclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

const testToken = "01234567890123456789012345678901"

func TestNewValidatesConfiguration(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		token   string
	}{
		{name: "missing URL", token: testToken},
		{name: "unsupported scheme", baseURL: "ftp://worker.internal", token: testToken},
		{name: "user info", baseURL: "https://user:pass@worker.internal", token: testToken},
		{name: "missing token", baseURL: "https://worker.internal"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(tc.baseURL, tc.token, 0); err == nil {
				t.Fatal("New accepted invalid configuration")
			}
		})
	}
}

func TestGetStatusDecodesWorkerResponse(t *testing.T) {
	companyID := uuid.New()
	entryID := uuid.NewString()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/engine/events/status" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}
		query := r.URL.Query()
		if query.Get("company_id") != companyID.String() || query.Get("source_system") != "pos" ||
			query.Get("idempotency_key") != "idem-1" {
			t.Fatalf("query = %v", query)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"POSTED","entry_id":"` + entryID + `"}`))
	}))
	defer server.Close()

	client, err := New(server.URL, testToken, 0)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer client.Close()
	result, err := client.GetStatus(context.Background(), companyID, "pos", "idem-1")
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	if result.Status != port.StatusPosted || result.EntryID != entryID {
		t.Fatalf("result = %+v", result)
	}
}

func TestGetStatusMapsNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
	}))
	defer server.Close()

	client, err := New(server.URL, testToken, 0)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, err = client.GetStatus(context.Background(), uuid.New(), "pos", "missing")
	if !errors.Is(err, port.ErrStatusNotFound) {
		t.Fatalf("GetStatus error = %v; want port.ErrStatusNotFound", err)
	}
}

func TestGetStatusRejectsMalformedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"entry_id":"missing-status"}`))
	}))
	defer server.Close()

	client, err := New(server.URL, testToken, 0)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := client.GetStatus(context.Background(), uuid.New(), "pos", "idem"); err == nil {
		t.Fatal("GetStatus accepted a response without status")
	}
}

func TestPingUsesWorkerReadiness(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := New(server.URL, testToken, 0)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := client.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}
