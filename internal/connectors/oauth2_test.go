package connectors

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeOAuthStore struct {
	token OAuthToken
	found bool
	saves int
}

func (s *fakeOAuthStore) Load(context.Context, uuid.UUID) (OAuthToken, error) {
	if !s.found {
		return OAuthToken{}, ErrOAuthTokenNotFound
	}
	return s.token, nil
}

func (s *fakeOAuthStore) Save(_ context.Context, _ uuid.UUID, token OAuthToken) error {
	s.token = token
	s.found = true
	s.saves++
	return nil
}

type oauthRoundTripper func(*http.Request) (*http.Response, error)

func (f oauthRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestOAuthClientCredentialsCachesAndRefreshesTokens(t *testing.T) {
	systemID := uuid.New()
	store := &fakeOAuthStore{}
	requests := 0
	client := &http.Client{Transport: oauthRoundTripper(func(request *http.Request) (*http.Response, error) {
		requests++
		user, password, ok := request.BasicAuth()
		if !ok || user != "client-id" || password != "client-secret" {
			t.Fatalf("OAuth client authentication missing: user=%q password-set=%t", user, password != "")
		}
		form, err := io.ReadAll(request.Body)
		if err != nil || !strings.Contains(string(form), "grant_type=client_credentials") {
			t.Fatalf("OAuth grant request=%q error=%v", form, err)
		}
		return oauthResponse(`{"access_token":"access-token","token_type":"Bearer","expires_in":3600}`), nil
	})}
	manager, err := newOAuth2TokenManager(OAuth2Config{
		SystemID: systemID, TokenURL: "https://auth.example.test/token", AllowedHosts: []string{"auth.example.test"},
		ClientID: "client-id", ClientSecret: "client-secret", Grant: OAuthClientCredentials,
	}, store, client)
	if err != nil {
		t.Fatal(err)
	}
	first, err := manager.AccessToken(context.Background())
	if err != nil || first != "access-token" {
		t.Fatalf("AccessToken()=%q error=%v", first, err)
	}
	second, err := manager.AccessToken(context.Background())
	if err != nil || second != first || requests != 1 {
		t.Fatalf("cached AccessToken()=%q error=%v requests=%d", second, err, requests)
	}
}

func TestOAuthRefreshTokenMustRotate(t *testing.T) {
	systemID := uuid.New()
	store := &fakeOAuthStore{
		found: true,
		token: OAuthToken{AccessToken: "expired", RefreshToken: "refresh-old", ExpiresAt: time.Now().Add(-time.Minute)},
	}
	client := &http.Client{Transport: oauthRoundTripper(func(request *http.Request) (*http.Response, error) {
		form, _ := io.ReadAll(request.Body)
		if !strings.Contains(string(form), "grant_type=refresh_token") ||
			!strings.Contains(string(form), "refresh_token=refresh-old") {
			t.Fatalf("refresh request body=%s", form)
		}
		return oauthResponse(`{"access_token":"access-new","refresh_token":"refresh-new","token_type":"Bearer","expires_in":3600}`), nil
	})}
	manager, err := newOAuth2TokenManager(OAuth2Config{
		SystemID: systemID, TokenURL: "https://auth.example.test/token", AllowedHosts: []string{"auth.example.test"},
		ClientID: "client-id", ClientSecret: "client-secret", Grant: OAuthRefreshToken,
	}, store, client)
	if err != nil {
		t.Fatal(err)
	}
	token, err := manager.AccessToken(context.Background())
	if err != nil || token != "access-new" || store.token.RefreshToken != "refresh-new" || store.saves != 1 {
		t.Fatalf("refresh AccessToken()=%q error=%v stored=%#v saves=%d", token, err, store.token, store.saves)
	}

	store.token.ExpiresAt = time.Now().Add(-time.Minute)
	store.token.RefreshToken = "refresh-same"
	client.Transport = oauthRoundTripper(func(*http.Request) (*http.Response, error) {
		return oauthResponse(`{"access_token":"access-new","refresh_token":"refresh-same","expires_in":3600}`), nil
	})
	manager.client = client
	if _, err := manager.AccessToken(context.Background()); err == nil {
		t.Fatal("refresh response that reused a refresh token was accepted")
	}
}

func oauthResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(body)),
	}
}
