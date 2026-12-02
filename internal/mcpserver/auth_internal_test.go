package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jersonmartinez/mcp-monday-projects/internal/config"
)

func writeToken(t *testing.T, expires time.Time) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "oauth.json")
	data, _ := json.Marshal(map[string]any{"access_token": "secret-access", "refresh_token": "secret-refresh", "scope": "me:read", "expires_at": expires})
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestOAuthStatusSourcesAndGuidance(t *testing.T) {
	now := time.Now()
	if out := oauthStatus(Options{}, now); out.TokenSource != config.TokenSourceAPIToken || out.OAuth != nil {
		t.Fatalf("default: %+v", out)
	}
	if out := oauthStatus(Options{TokenSource: config.TokenSourceRequest}, now); out.TokenSource != config.TokenSourceRequest || out.OAuth != nil {
		t.Fatalf("request: %+v", out)
	}
	cases := map[string]struct {
		expires time.Time
		guide   string
	}{
		"healthy": {now.Add(5 * time.Hour), ""},
		"soon":    {now.Add(10 * time.Minute), "within an hour"},
		"expired": {now.Add(-time.Minute), "expired"},
	}
	for name, c := range cases {
		out := oauthStatus(Options{TokenSource: config.TokenSourceOAuthFile, OAuthTokenFile: writeToken(t, c.expires)}, now)
		if out.OAuth == nil || !out.OAuth.Authorized {
			t.Fatalf("%s: %+v", name, out)
		}
		if (c.guide == "" && out.Guidance != "") || !strings.Contains(out.Guidance, c.guide) {
			t.Errorf("%s: guidance %q", name, out.Guidance)
		}
		raw, _ := json.Marshal(out)
		if strings.Contains(string(raw), "secret-") {
			t.Fatalf("%s: output leaks token values: %s", name, raw)
		}
	}
	missing := oauthStatus(Options{TokenSource: config.TokenSourceOAuthFile, OAuthTokenFile: filepath.Join(t.TempDir(), "none.json")}, now)
	if missing.OAuth == nil || missing.OAuth.Authorized || !strings.Contains(missing.Guidance, "login") {
		t.Fatalf("missing: %+v", missing)
	}
}
