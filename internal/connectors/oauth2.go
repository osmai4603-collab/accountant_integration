package connectors

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/netguard"
)

var ErrOAuthTokenNotFound = errors.New("connectors: OAuth token not found")

type OAuthGrant string

const (
	OAuthClientCredentials OAuthGrant = "client_credentials"
	OAuthRefreshToken      OAuthGrant = "refresh_token"
)

type OAuthToken struct {
	AccessToken  string
	RefreshToken string
	TokenType    string
	ExpiresAt    time.Time
}

type OAuthTokenStore interface {
	Load(context.Context, uuid.UUID) (OAuthToken, error)
	Save(context.Context, uuid.UUID, OAuthToken) error
}

type OAuthTokenLocker interface {
	Lock(context.Context, uuid.UUID) (func(context.Context) error, error)
}

type OAuth2Config struct {
	SystemID            uuid.UUID
	TokenURL            string
	AllowedHosts        []string
	ClientID            string
	ClientSecret        string
	InitialRefreshToken string
	Scope               string
	Grant               OAuthGrant
}

type OAuth2TokenManager struct {
	config OAuth2Config
	store  OAuthTokenStore
	client *http.Client
	clock  func() time.Time
	mu     sync.Mutex
}

type oauthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

func NewOAuth2TokenManager(config OAuth2Config, store OAuthTokenStore) (*OAuth2TokenManager, error) {
	client, err := netguard.NewPublicHTTPClient(15 * time.Second)
	if err != nil {
		return nil, err
	}
	return newOAuth2TokenManager(config, store, client)
}

func newOAuth2TokenManager(config OAuth2Config, store OAuthTokenStore, client *http.Client) (*OAuth2TokenManager, error) {
	target, err := url.Parse(strings.TrimSpace(config.TokenURL))
	if err != nil || target.Scheme != "https" || target.Host == "" || target.User != nil ||
		target.Fragment != "" || strings.TrimSpace(config.ClientID) == "" ||
		strings.TrimSpace(config.ClientSecret) == "" || config.SystemID == uuid.Nil ||
		store == nil || client == nil || (config.Grant != OAuthClientCredentials && config.Grant != OAuthRefreshToken) {
		return nil, errors.New("connectors: invalid OAuth2 token manager configuration")
	}
	if err := netguard.ValidateURLHost(target.Hostname(), config.AllowedHosts); err != nil {
		return nil, errors.New("connectors: OAuth2 token endpoint host is not allowed")
	}
	return &OAuth2TokenManager{config: config, store: store, client: client, clock: time.Now}, nil
}

func (m *OAuth2TokenManager) AccessToken(ctx context.Context) (accessToken string, resultErr error) {
	if m == nil || m.store == nil || m.client == nil {
		return "", errors.New("connectors: OAuth2 token manager is not configured")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if locker, ok := m.store.(OAuthTokenLocker); ok {
		unlock, err := locker.Lock(ctx, m.config.SystemID)
		if err != nil {
			return "", fmt.Errorf("connectors: lock OAuth token refresh: %w", err)
		}
		defer func() {
			unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if err := unlock(unlockCtx); err != nil {
				accessToken = ""
				resultErr = errors.Join(resultErr, fmt.Errorf("connectors: release OAuth token refresh lock: %w", err))
			}
		}()
	}
	current, err := m.store.Load(ctx, m.config.SystemID)
	if err != nil && !errors.Is(err, ErrOAuthTokenNotFound) {
		return "", fmt.Errorf("connectors: load OAuth token: %w", err)
	}
	now := time.Now
	if m.clock != nil {
		now = m.clock
	}
	if err == nil && current.AccessToken != "" && current.ExpiresAt.After(now().Add(time.Minute)) {
		return current.AccessToken, nil
	}
	grant := m.config.Grant
	refreshToken := current.RefreshToken
	if refreshToken == "" {
		refreshToken = m.config.InitialRefreshToken
	}
	if grant == OAuthRefreshToken && refreshToken == "" {
		return "", errors.New("connectors: OAuth refresh token is unavailable")
	}
	updated, err := m.requestToken(ctx, grant, refreshToken)
	if err != nil {
		return "", err
	}
	if err := m.store.Save(ctx, m.config.SystemID, updated); err != nil {
		return "", fmt.Errorf("connectors: persist OAuth token: %w", err)
	}
	return updated.AccessToken, nil
}

func (m *OAuth2TokenManager) requestToken(ctx context.Context, grant OAuthGrant, refreshToken string) (OAuthToken, error) {
	form := url.Values{"grant_type": {string(grant)}}
	if m.config.Scope != "" {
		form.Set("scope", m.config.Scope)
	}
	if grant == OAuthRefreshToken {
		form.Set("refresh_token", refreshToken)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, m.config.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthToken{}, fmt.Errorf("connectors: build OAuth token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(m.config.ClientID, m.config.ClientSecret)
	response, err := m.client.Do(request)
	if err != nil {
		return OAuthToken{}, fmt.Errorf("connectors: OAuth token request failed: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20+1))
	if err != nil {
		return OAuthToken{}, fmt.Errorf("connectors: read OAuth token response: %w", err)
	}
	if len(body) > 1<<20 {
		return OAuthToken{}, errors.New("connectors: OAuth token response exceeds 1 MiB")
	}
	if err := checkHTTPResponse(response); err != nil {
		return OAuthToken{}, err
	}
	var result oauthTokenResponse
	if err := json.Unmarshal(body, &result); err != nil || result.AccessToken == "" ||
		result.ExpiresIn <= 0 || result.ExpiresIn > int64((365*24*time.Hour)/time.Second) {
		return OAuthToken{}, errors.New("connectors: invalid OAuth token response")
	}
	if grant == OAuthRefreshToken && (result.RefreshToken == "" || result.RefreshToken == refreshToken) {
		return OAuthToken{}, errors.New("connectors: OAuth refresh token rotation was not returned")
	}
	if result.TokenType == "" {
		result.TokenType = "Bearer"
	}
	return OAuthToken{
		AccessToken: result.AccessToken, RefreshToken: result.RefreshToken, TokenType: result.TokenType,
		ExpiresAt: time.Now().Add(time.Duration(result.ExpiresIn) * time.Second).UTC(),
	}, nil
}

type TokenCipher interface {
	Encrypt([]byte, []byte) ([]byte, error)
	Decrypt([]byte, []byte) ([]byte, error)
}

type AESGCMTokenCipher struct {
	aead cipher.AEAD
}

func NewAESGCMTokenCipher(key []byte) (*AESGCMTokenCipher, error) {
	if len(key) != 32 {
		return nil, errors.New("connectors: token encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("connectors: create token cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("connectors: create token AEAD: %w", err)
	}
	return &AESGCMTokenCipher{aead: aead}, nil
}

func (c *AESGCMTokenCipher) Encrypt(plaintext, associatedData []byte) ([]byte, error) {
	if c == nil || c.aead == nil || len(plaintext) == 0 {
		return nil, errors.New("connectors: cannot encrypt empty or unconfigured token")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("connectors: create token nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, plaintext, associatedData), nil
}

func (c *AESGCMTokenCipher) Decrypt(ciphertext, associatedData []byte) ([]byte, error) {
	if c == nil || c.aead == nil || len(ciphertext) < c.aead.NonceSize()+c.aead.Overhead() {
		return nil, errors.New("connectors: invalid encrypted token")
	}
	nonce, payload := ciphertext[:c.aead.NonceSize()], ciphertext[c.aead.NonceSize():]
	plaintext, err := c.aead.Open(nil, nonce, payload, associatedData)
	if err != nil {
		return nil, errors.New("connectors: decrypt token failed")
	}
	return plaintext, nil
}
