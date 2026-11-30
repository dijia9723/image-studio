package codex

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalImageAPIUsesOnlySelectedProviderCredentials(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	const fileKey = "fixture-api-key"
	const envKey = "fixture-env-key"
	t.Setenv("IMAGE_STUDIO_TEST_PROVIDER_API_KEY", envKey)
	tests := []struct {
		name, config, auth, wantURL, wantKey string
	}{
		{
			name: "configured OpenAI gateway",
			config: `openai_base_url = "http://127.0.0.1:15721/v1"
[model_providers.custom]
base_url = "https://inactive.example/v1"
experimental_bearer_token = "inactive-key"
`,
			auth:    `{"auth_mode":"apikey","OPENAI_API_KEY":"fixture-api-key"}`,
			wantURL: "http://127.0.0.1:15721/v1",
			wantKey: fileKey,
		},
		{
			name: "selected custom provider",
			config: `model_provider = "custom"
openai_base_url = "https://inactive.example/v1"
[model_providers.custom]
base_url = "https://configured.example/v1"
env_key = "IMAGE_STUDIO_TEST_PROVIDER_API_KEY"
`,
			auth:    `{"auth_mode":"apikey","OPENAI_API_KEY":"unused"}`,
			wantURL: "https://configured.example/v1",
			wantKey: envKey,
		},
		{
			name:   "ChatGPT login uses native tool",
			config: `openai_base_url = "http://127.0.0.1:15721/v1"`,
			auth:   `{"auth_mode":"chatgpt","OPENAI_API_KEY":"stale-key","tokens":{"access_token":"fixture-token"}}`,
		},
		{
			name:   "configured keyring is not read from a stale file",
			config: "openai_base_url = \"http://127.0.0.1:15721/v1\"\ncli_auth_credentials_store = \"keyring\"\n",
			auth:   `{"auth_mode":"apikey","OPENAI_API_KEY":"stale-key"}`,
		},
		{
			name:   "skip URLs with embedded credentials",
			config: `openai_base_url = "https://configured.example/v1?credential=fixture"`,
			auth:   `{"auth_mode":"apikey","OPENAI_API_KEY":"fixture-api-key"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(tt.config), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(tt.auth), 0o600); err != nil {
				t.Fatal(err)
			}
			baseURL, key := LocalImageAPI()
			if baseURL != tt.wantURL || key != tt.wantKey {
				t.Fatalf("unexpected local API route or credential selection (base URL matched: %t)", baseURL == tt.wantURL)
			}
		})
	}
}
