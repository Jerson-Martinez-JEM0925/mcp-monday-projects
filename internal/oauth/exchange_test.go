package oauth

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testConfig(url string) Config {
	return Config{ClientID: "client", ClientSecret: "secret", RedirectURI: defaultRedirectURI,
		TokenURL: url, HTTPClient: http.DefaultClient}
}

func TestExchangeSendsScalarJSONFields(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Errorf("body is not JSON: %v", err)
		}
		_, _ = w.Write([]byte(`{"access_token":"a","refresh_token":"r","token_type":"Bearer","expires_in":3600}`))
	}))
	defer srv.Close()

	if _, err := Exchange(context.Background(), testConfig(srv.URL), "the-code", "the-verifier"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"grant_type": "authorization_code", "code": "the-code", "code_verifier": "the-verifier",
		"redirect_uri": defaultRedirectURI, "client_id": "client", "client_secret": "secret"}
	for key, value := range want {
		if s, ok := got[key].(string); !ok || s != value {
			t.Errorf("field %s = %#v, want string %q", key, got[key], value)
		}
	}
}

func TestRefreshSendsScalarJSONFields(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		_, _ = w.Write([]byte(`{"access_token":"a2","refresh_token":"r2","expires_in":3600}`))
	}))
	defer srv.Close()

	if _, err := Refresh(context.Background(), testConfig(srv.URL), Token{RefreshToken: "old"}); err != nil {
		t.Fatal(err)
	}
	if s, ok := got["refresh_token"].(string); !ok || s != "old" {
		t.Errorf("refresh_token = %#v, want string", got["refresh_token"])
	}
	if s, ok := got["grant_type"].(string); !ok || s != "refresh_token" {
		t.Errorf("grant_type = %#v, want string", got["grant_type"])
	}
}

func TestExchangeErrorReportsOAuthCodeWithoutDescription(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"code the-code is invalid"}`))
	}))
	defer srv.Close()

	_, err := Exchange(context.Background(), testConfig(srv.URL), "the-code", "v")
	if err == nil || !strings.Contains(err.Error(), "HTTP 400 (invalid_grant)") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "the-code") {
		t.Fatalf("error leaks provider description: %v", err)
	}
}

func TestExchangeErrorIgnoresNonCodeErrorValues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"Bad things: secret=abc"}`))
	}))
	defer srv.Close()

	_, err := Exchange(context.Background(), testConfig(srv.URL), "c", "v")
	if err == nil || err.Error() != "OAuth token endpoint returned HTTP 400" {
		t.Fatalf("err = %v", err)
	}
}

func TestCallbackTimeoutFromEnv(t *testing.T) {
	base := map[string]string{"MCP_OAUTH_CLIENT_ID": "c", "MCP_OAUTH_CLIENT_SECRET": "s", "MCP_OAUTH_TOKEN_FILE": "/tmp/t.json"}
	load := func(timeout string) (Config, error) {
		return ConfigFromEnv(func(k string) string {
			if k == "MCP_OAUTH_CALLBACK_TIMEOUT" {
				return timeout
			}
			return base[k]
		})
	}
	if cfg, err := load(""); err != nil || cfg.CallbackTimeout != defaultCallbackTimeout {
		t.Fatalf("default: %v %v", cfg.CallbackTimeout, err)
	}
	if cfg, err := load("15m"); err != nil || cfg.CallbackTimeout.String() != "15m0s" {
		t.Fatalf("15m: %v %v", cfg.CallbackTimeout, err)
	}
	for _, bad := range []string{"abc", "30s", "2h"} {
		if _, err := load(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	if (Config{}).callbackTimeout() != defaultCallbackTimeout {
		t.Fatal("zero config must use the default timeout")
	}
}
