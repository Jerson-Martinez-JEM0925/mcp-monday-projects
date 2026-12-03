package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTokenStatus(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	if st := TokenStatus(filepath.Join(dir, "missing.json"), now); st.Authorized || !strings.Contains(st.Error, "login") {
		t.Fatalf("missing: %+v", st)
	}
	valid := filepath.Join(dir, "valid.json")
	if err := saveToken(valid, Token{AccessToken: "secret-access", RefreshToken: "secret-refresh", Scope: "me:read boards:read", Region: "use1", ExpiresAt: now.Add(2 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	st := TokenStatus(valid, now)
	if !st.Authorized || st.Expired || st.ExpiresInSeconds != 7200 || !st.RefreshTokenSet || len(st.Scopes) != 2 || st.Region != "use1" {
		t.Fatalf("valid: %+v", st)
	}
	expired := filepath.Join(dir, "expired.json")
	if err := saveToken(expired, Token{AccessToken: "a", ExpiresAt: now.Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if st := TokenStatus(expired, now); !st.Expired || st.ExpiresInSeconds != 0 || st.RefreshTokenSet {
		t.Fatalf("expired: %+v", st)
	}
}

func TestRefreshOnStartup(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"access_token":"new","refresh_token":"r2","expires_in":86400}`))
	}))
	defer srv.Close()
	// The token endpoint must be https in ConfigFromEnv; point the HTTP
	// client at the test server through a transport that rewrites the URL.
	file := filepath.Join(t.TempDir(), "oauth.json")
	env := map[string]string{
		"MCP_OAUTH_TOKEN_FILE": file, "MCP_OAUTH_CLIENT_ID": "c", "MCP_OAUTH_CLIENT_SECRET": "s",
		"MCP_OAUTH_TOKEN_URL": "https://auth.test/token",
	}
	getenv := func(k string) string { return env[k] }
	origClient := defaultHTTPClient
	defaultHTTPClient = func() *http.Client { return &http.Client{Transport: rewriteTo(srv.URL)} }
	defer func() { defaultHTTPClient = origClient }()

	if err := saveToken(file, Token{AccessToken: "old", RefreshToken: "r1", ExpiresAt: time.Now().Add(30 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	refreshed, err := RefreshOnStartup(context.Background(), getenv)
	if err != nil || !refreshed || calls.Load() != 1 {
		t.Fatalf("near expiry: refreshed=%t err=%v calls=%d", refreshed, err, calls.Load())
	}
	if tok, _ := LoadToken(file); tok.AccessToken != "new" || tok.RefreshToken != "r2" {
		t.Fatalf("stored token not rotated: %+v", tok)
	}
	if refreshed, err := RefreshOnStartup(context.Background(), getenv); err != nil || refreshed || calls.Load() != 1 {
		t.Fatalf("fresh token must not refresh: %t %v %d", refreshed, err, calls.Load())
	}

	noop := map[string]map[string]string{
		"no file":         {"MCP_OAUTH_TOKEN_FILE": ""},
		"api token wins":  {"MONDAY_API_TOKEN": "tok"},
		"named token env": {"MONDAY_API_TOKEN_ENV": "OTHER", "OTHER": "tok"},
		"no client id":    {"MCP_OAUTH_CLIENT_ID": ""},
	}
	for name, override := range noop {
		merged := func(k string) string {
			if v, ok := override[k]; ok {
				return v
			}
			return env[k]
		}
		if refreshed, err := RefreshOnStartup(context.Background(), merged); err != nil || refreshed {
			t.Errorf("%s: refreshed=%t err=%v", name, refreshed, err)
		}
	}
	bad := func(k string) string {
		if k == "MCP_OAUTH_REFRESH_WINDOW" {
			return "48h"
		}
		return env[k]
	}
	if _, err := RefreshOnStartup(context.Background(), bad); err == nil {
		t.Fatal("out-of-range window accepted")
	}
}

// rewriteTo sends every request to target, keeping the path and body.
type rewriteTo string

func (r rewriteTo) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	u := *req.URL
	target, _ := http.NewRequest(req.Method, string(r), nil)
	u.Scheme, u.Host = target.URL.Scheme, target.URL.Host
	clone.URL = &u
	clone.Host = target.URL.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func TestRefreshKeepsScopeAndRegionWhenOmitted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"a2","refresh_token":"r2","expires_in":3600}`))
	}))
	defer srv.Close()
	c := Config{ClientID: "c", ClientSecret: "s", TokenURL: srv.URL, HTTPClient: http.DefaultClient}
	fresh, err := Refresh(context.Background(), c, Token{RefreshToken: "r1", Scope: "me:read boards:read", Region: "use1"})
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Scope != "me:read boards:read" || fresh.Region != "use1" || fresh.AccessToken != "a2" {
		t.Fatalf("fresh = %+v", fresh)
	}
}
