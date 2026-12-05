package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/netguard"
	"github.com/osmai4603-collab/accountant_integration/internal/security"
)

func connectorCompanyScope(w http.ResponseWriter, r *http.Request, h *Handler, p security.ActorPrincipal, action string) (uuid.UUID, bool) {
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		writeError(w, http.StatusBadRequest, "COMPANY_SCOPE_REQUIRED")
		return uuid.Nil, false
	}
	if err := h.tenant.RequireCompany(p, p.TenantID, companyID); err != nil {
		if h.auditDenied(w, r, p, action, companyID.String()) {
			writeError(w, http.StatusForbidden, "FORBIDDEN")
		}
		return uuid.Nil, false
	}
	return companyID, true
}

func connectorPathScope(w http.ResponseWriter, r *http.Request, h *Handler, p security.ActorPrincipal, action string) (uuid.UUID, uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
	if err != nil || id == uuid.Nil {
		writeError(w, http.StatusBadRequest, "INVALID_CONNECTOR_SYSTEM_ID")
		return uuid.Nil, uuid.Nil, false
	}
	companyID, ok := connectorCompanyScope(w, r, h, p, action)
	return id, companyID, ok
}

func validSecretRef(value string) bool {
	if len(value) == 0 || len(value) > 200 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || strings.ContainsRune("._:/-", char) {
			continue
		}
		return false
	}
	return true
}

func validConnectorSettings(kind string, raw json.RawMessage) bool {
	if !json.Valid(raw) {
		return false
	}
	var settings map[string]json.RawMessage
	if json.Unmarshal(raw, &settings) != nil || settings == nil {
		return false
	}
	if kind != "REST_PULL" {
		return len(settings) == 0
	}
	for key, value := range settings {
		switch key {
		case "base_url", "check_url":
			var text string
			if json.Unmarshal(value, &text) != nil {
				return false
			}
			parsed, err := url.ParseRequestURI(text)
			if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
				return false
			}
		case "allowed_hosts":
			var hosts []string
			if json.Unmarshal(value, &hosts) != nil || len(hosts) == 0 {
				return false
			}
			for _, host := range hosts {
				if strings.TrimSpace(host) != host || host == "" || strings.ContainsAny(host, "/:@?#[]*") {
					return false
				}
			}
		case "require_https":
			var enabled bool
			if json.Unmarshal(value, &enabled) != nil || !enabled {
				return false
			}
		case "page_limit":
			var limit int
			if json.Unmarshal(value, &limit) != nil || limit < 1 || limit > 10000 {
				return false
			}
		case "retries":
			var retries int
			if json.Unmarshal(value, &retries) != nil || retries < 0 || retries > 10 {
				return false
			}
		case "cursor_param":
			var cursor string
			if json.Unmarshal(value, &cursor) != nil || len(cursor) > 100 {
				return false
			}
		case "oauth":
			var oauth struct {
				TokenURL               string   `json:"token_url"`
				AllowedHosts           []string `json:"allowed_hosts"`
				ClientID               string   `json:"client_id"`
				ClientSecretRef        string   `json:"client_secret_ref"`
				InitialRefreshTokenRef string   `json:"initial_refresh_token_ref"`
				Scope                  string   `json:"scope"`
				Grant                  string   `json:"grant"`
			}
			decoder := json.NewDecoder(bytes.NewReader(value))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&oauth) != nil || oauth.ClientID == "" || !validSecretRef(oauth.ClientSecretRef) ||
				len(oauth.AllowedHosts) == 0 || (oauth.Grant != "client_credentials" && oauth.Grant != "refresh_token") ||
				(oauth.Grant == "refresh_token" && !validSecretRef(oauth.InitialRefreshTokenRef)) {
				return false
			}
			tokenURL, err := url.Parse(oauth.TokenURL)
			if err != nil || tokenURL.Scheme != "https" || tokenURL.Host == "" ||
				tokenURL.User != nil || tokenURL.Fragment != "" ||
				netguard.ValidateURLHost(tokenURL.Hostname(), oauth.AllowedHosts) != nil {
				return false
			}
		default:
			return false
		}
	}
	baseRaw, base := settings["base_url"]
	hostsRaw, allowedHosts := settings["allowed_hosts"]
	requireHTTPS, configuredHTTPS := settings["require_https"]
	var httpsEnabled bool
	if !base || !allowedHosts || !configuredHTTPS || json.Unmarshal(requireHTTPS, &httpsEnabled) != nil || !httpsEnabled {
		return false
	}
	var baseURL string
	var hosts []string
	if json.Unmarshal(baseRaw, &baseURL) != nil || json.Unmarshal(hostsRaw, &hosts) != nil {
		return false
	}
	parsedBase, err := url.Parse(baseURL)
	if err != nil || parsedBase.Scheme != "https" || netguard.ValidateURLHost(parsedBase.Hostname(), hosts) != nil {
		return false
	}
	if checkRaw, exists := settings["check_url"]; exists {
		var checkURL string
		if json.Unmarshal(checkRaw, &checkURL) != nil {
			return false
		}
		parsedCheck, err := url.Parse(checkURL)
		if err != nil || parsedCheck.Scheme != "https" || netguard.ValidateURLHost(parsedCheck.Hostname(), hosts) != nil {
			return false
		}
	}
	return true
}
