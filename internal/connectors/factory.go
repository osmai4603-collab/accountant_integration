package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrUnregisteredConnectorType = errors.New("connectors: connector type is not registered")

type PullFactoryContext struct {
	System        ConnectedSystem
	Settings      json.RawMessage
	EncryptionKey []byte
	ResolveSecret func(string) ([]byte, error)
	NewTokenStore func(TokenCipher) (OAuthTokenStore, error)
}

type ConnectorFactory interface {
	ConnectorType() string
	Create(context.Context, PullFactoryContext) (Connector, error)
}

type ConnectorFactoryRegistry struct {
	factories map[string]ConnectorFactory
}

func NewConnectorFactoryRegistry() *ConnectorFactoryRegistry {
	registry := &ConnectorFactoryRegistry{factories: make(map[string]ConnectorFactory)}
	_ = registry.Register(NewRESTPullFactory())
	return registry
}

func (r *ConnectorFactoryRegistry) Register(factory ConnectorFactory) error {
	if r == nil || factory == nil || strings.TrimSpace(factory.ConnectorType()) == "" {
		return errors.New("connectors: factory and connector type are required")
	}
	connectorType := strings.TrimSpace(factory.ConnectorType())
	if r.factories == nil {
		r.factories = make(map[string]ConnectorFactory)
	}
	if _, exists := r.factories[connectorType]; exists {
		return fmt.Errorf("connectors: connector factory already registered for %s", connectorType)
	}
	r.factories[connectorType] = factory
	return nil
}

func (r *ConnectorFactoryRegistry) Create(ctx context.Context, connectorType string, factoryContext PullFactoryContext) (Connector, error) {
	if r == nil {
		return nil, ErrUnregisteredConnectorType
	}
	factory, ok := r.factories[strings.TrimSpace(connectorType)]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnregisteredConnectorType, connectorType)
	}
	return factory.Create(ctx, factoryContext)
}

func (r *ConnectorFactoryRegistry) RegisteredTypes() []string {
	if r == nil {
		return nil
	}
	types := make([]string, 0, len(r.factories))
	for connectorType := range r.factories {
		types = append(types, connectorType)
	}
	return types
}

type RESTPullFactory struct{}

func NewRESTPullFactory() *RESTPullFactory { return &RESTPullFactory{} }

func (*RESTPullFactory) ConnectorType() string { return "REST_PULL" }

type restPullFactorySettings struct {
	BaseURL      string   `json:"base_url"`
	CheckURL     string   `json:"check_url"`
	AllowedHosts []string `json:"allowed_hosts"`
	CursorParam  string   `json:"cursor_param"`
	RequireHTTPS bool     `json:"require_https"`
	PageLimit    int      `json:"page_limit"`
	Retries      int      `json:"retries"`
	OAuth        *struct {
		TokenURL               string   `json:"token_url"`
		AllowedHosts           []string `json:"allowed_hosts"`
		ClientID               string   `json:"client_id"`
		ClientSecretRef        string   `json:"client_secret_ref"`
		InitialRefreshTokenRef string   `json:"initial_refresh_token_ref"`
		Scope                  string   `json:"scope"`
		Grant                  string   `json:"grant"`
	} `json:"oauth,omitempty"`
}

func (*RESTPullFactory) Create(ctx context.Context, factoryContext PullFactoryContext) (Connector, error) {
	var settings restPullFactorySettings
	decoder := json.NewDecoder(strings.NewReader(string(factoryContext.Settings)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		return nil, fmt.Errorf("connectors: invalid REST settings: %w", err)
	}
	if !settings.RequireHTTPS || len(settings.AllowedHosts) == 0 {
		return nil, errors.New("connectors: insecure REST connector configuration")
	}
	bearerToken := func(context.Context) (string, error) { return "", nil }
	if settings.OAuth != nil {
		if len(factoryContext.EncryptionKey) != 32 {
			return nil, errors.New("connectors: missing OAuth token encryption key")
		}
		if factoryContext.ResolveSecret == nil || factoryContext.NewTokenStore == nil {
			return nil, errors.New("connectors: OAuth secret resolver and token store are required")
		}
		clientSecret, err := factoryContext.ResolveSecret(settings.OAuth.ClientSecretRef)
		if err != nil {
			return nil, fmt.Errorf("connectors: resolve OAuth client secret: %w", err)
		}
		initialRefresh := ""
		if settings.OAuth.InitialRefreshTokenRef != "" {
			refresh, err := factoryContext.ResolveSecret(settings.OAuth.InitialRefreshTokenRef)
			if err != nil {
				return nil, fmt.Errorf("connectors: resolve OAuth initial refresh token: %w", err)
			}
			initialRefresh = string(refresh)
		}
		tokenCipher, err := NewAESGCMTokenCipher(factoryContext.EncryptionKey)
		if err != nil {
			return nil, err
		}
		tokenStore, err := factoryContext.NewTokenStore(tokenCipher)
		if err != nil {
			return nil, err
		}
		tokenManager, err := NewOAuth2TokenManager(OAuth2Config{
			SystemID: factoryContext.System.ID, TokenURL: settings.OAuth.TokenURL,
			AllowedHosts: settings.OAuth.AllowedHosts, ClientID: settings.OAuth.ClientID,
			ClientSecret: string(clientSecret), InitialRefreshToken: initialRefresh,
			Scope: settings.OAuth.Scope, Grant: OAuthGrant(settings.OAuth.Grant),
		}, tokenStore)
		if err != nil {
			return nil, err
		}
		bearerToken = tokenManager.AccessToken
	}
	return NewRESTPullConnector(RESTPullConfig{
		BaseURL: settings.BaseURL, CheckURL: settings.CheckURL, AllowedHosts: settings.AllowedHosts,
		CursorParam: settings.CursorParam, RequireHTTPS: true, PageLimit: settings.PageLimit,
		Retries: settings.Retries, BearerToken: bearerToken,
		Mapper: restPullMapper(factoryContext.System),
	})
}

func restPullMapper(system ConnectedSystem) RESTRecordMapper {
	return func(raw json.RawMessage) (InboundRecord, error) {
		var event struct {
			TenantID       string `json:"tenant_id"`
			CompanyID      string `json:"company_id"`
			LedgerID       string `json:"ledger_id"`
			SourceEventID  string `json:"source_event_id"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := json.Unmarshal(raw, &event); err != nil {
			return InboundRecord{}, errors.New("REST record is not a valid JSON event")
		}
		if event.TenantID != system.TenantID || event.CompanyID != system.CompanyID.String() {
			return InboundRecord{}, errors.New("REST record does not match the registered tenant and company")
		}
		ledgerID := strings.TrimSpace(event.LedgerID)
		if ledgerID == "" {
			if len(system.AllowedLedgerIDs) != 1 {
				return InboundRecord{}, errors.New("REST record must identify one of the registered allowed ledgers")
			}
			ledgerID = system.AllowedLedgerIDs[0]
		}
		allowedLedger := false
		for _, allowed := range system.AllowedLedgerIDs {
			if ledgerID == allowed {
				allowedLedger = true
				break
			}
		}
		if !allowedLedger {
			return InboundRecord{}, errors.New("REST record ledger is not allowed for the connected system")
		}
		key := strings.TrimSpace(event.IdempotencyKey)
		if key == "" {
			key = strings.TrimSpace(event.SourceEventID)
		}
		if key == "" {
			return InboundRecord{}, errors.New("REST record requires idempotency_key or source_event_id")
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(raw, &body); err != nil {
			return InboundRecord{}, errors.New("REST record must be a JSON object")
		}
		body["ledger_id"], _ = json.Marshal(ledgerID)
		updated, err := json.Marshal(body)
		if err != nil {
			return InboundRecord{}, err
		}
		return InboundRecord{
			Message:        RawInboundMessage{SourceSystem: system.SourceSystem, Body: updated, ReceivedAt: time.Now().UTC()},
			IdempotencyKey: key,
		}, nil
	}
}
