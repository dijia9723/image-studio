package codex

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type imageAPIConfig struct {
	ModelProvider    string                   `toml:"model_provider"`
	OpenAIBaseURL    string                   `toml:"openai_base_url"`
	ModelProviders   map[string]imageProvider `toml:"model_providers"`
	CredentialsStore string                   `toml:"cli_auth_credentials_store"`
}

type imageProvider struct {
	BaseURL            string            `toml:"base_url"`
	RequiresOpenAIAuth bool              `toml:"requires_openai_auth"`
	EnvKey             string            `toml:"env_key"`
	BearerToken        string            `toml:"experimental_bearer_token"`
	Auth               map[string]any    `toml:"auth"`
	GatewayOAuth       map[string]any    `toml:"gateway_oauth"`
	QueryParams        map[string]string `toml:"query_params"`
	Headers            map[string]string `toml:"http_headers"`
	EnvHeaders         map[string]string `toml:"env_http_headers"`
}

// LocalImageAPI reuses a gateway explicitly configured in Codex's user settings.
// The returned credentials are for the matching upstream and are kept in memory.
func LocalImageAPI() (baseURL, apiKey string) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", ""
		}
		home = filepath.Join(userHome, ".codex")
	}
	if !filepath.IsAbs(home) {
		return "", ""
	}
	var cfg imageAPIConfig
	raw, err := os.ReadFile(filepath.Join(home, "config.toml"))
	if err != nil || toml.Unmarshal(raw, &cfg) != nil {
		return "", ""
	}
	provider, ok := cfg.ModelProviders[cfg.ModelProvider]
	switch cfg.ModelProvider {
	case "", "openai":
		provider = imageProvider{BaseURL: cfg.OpenAIBaseURL, RequiresOpenAIAuth: true}
	default:
		if !ok || len(provider.Auth) != 0 || len(provider.GatewayOAuth) != 0 ||
			len(provider.QueryParams) != 0 || len(provider.Headers) != 0 || len(provider.EnvHeaders) != 0 {
			return "", ""
		}
	}
	baseURL = strings.TrimSpace(provider.BaseURL)
	endpoint, err := url.Parse(baseURL)
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") ||
		endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return "", ""
	}
	switch {
	case provider.RequiresOpenAIAuth:
		apiKey = fileAPIKey(home, cfg.CredentialsStore)
	case provider.EnvKey != "":
		apiKey = strings.TrimSpace(os.Getenv(provider.EnvKey))
	default:
		apiKey = strings.TrimSpace(provider.BearerToken)
	}
	if apiKey == "" {
		return "", ""
	}
	return baseURL, apiKey
}

func fileAPIKey(home, store string) string {
	if store != "" && store != "file" {
		return ""
	}
	var auth struct {
		Mode   string          `json:"auth_mode"`
		APIKey string          `json:"OPENAI_API_KEY"`
		Tokens json.RawMessage `json:"tokens"`
	}
	raw, err := os.ReadFile(filepath.Join(home, "auth.json"))
	if err != nil || json.Unmarshal(raw, &auth) != nil {
		return ""
	}
	if auth.Mode == "apikey" || (auth.Mode == "" && (len(auth.Tokens) == 0 || string(auth.Tokens) == "null")) {
		return strings.TrimSpace(auth.APIKey)
	}
	return ""
}
