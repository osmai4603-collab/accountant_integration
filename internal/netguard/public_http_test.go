package netguard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestIsPublicIPRejectsNonPublicAddressRanges(t *testing.T) {
	for _, value := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.64.0.1", "::1", "fc00::1"} {
		t.Run(value, func(t *testing.T) {
			if IsPublicIP(netip.MustParseAddr(value)) {
				t.Fatalf("IsPublicIP(%q) = true", value)
			}
		})
	}
	if !IsPublicIP(netip.MustParseAddr("8.8.8.8")) {
		t.Fatal("IsPublicIP(public address) = false")
	}
}

func TestPublicHTTPClientBlocksLoopbackAndRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/target", http.StatusFound)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client, err := NewPublicHTTPClient(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get(server.URL); err == nil {
		t.Fatal("public HTTP client reached a loopback listener")
	}
	if client.CheckRedirect == nil {
		t.Fatal("public HTTP client permits default redirect handling")
	}
	err = client.CheckRedirect(&http.Request{}, nil)
	if err != http.ErrUseLastResponse {
		t.Fatalf("CheckRedirect() = %v, want ErrUseLastResponse", err)
	}
	if _, err := client.Transport.(*http.Transport).DialContext(context.Background(), "tcp", "127.0.0.1:80"); err == nil {
		t.Fatal("transport dialed a loopback IP")
	}
}
