package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadReportsTokenSource(t *testing.T) {
	t.Setenv("MONDAY_API_TOKEN", "test-token")
	t.Setenv("MCP_OAUTH_TOKEN_FILE", "")
	cfg, err := Load()
	if err != nil || cfg.TokenSource != TokenSourceAPIToken {
		t.Fatalf("api token: %q %v", cfg.TokenSource, err)
	}

	file := filepath.Join(t.TempDir(), "oauth.json")
	expires := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if err := os.WriteFile(file, []byte(`{"access_token":"oauth-access","refresh_token":"r","expires_at":"`+expires+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MONDAY_API_TOKEN", "")
	t.Setenv("MCP_OAUTH_TOKEN_FILE", file)
	cfg, err = Load()
	if err != nil || cfg.TokenSource != TokenSourceOAuthFile || cfg.APIToken != "oauth-access" || cfg.OAuthTokenFile != file {
		t.Fatalf("oauth file: source=%q err=%v", cfg.TokenSource, err)
	}
}
