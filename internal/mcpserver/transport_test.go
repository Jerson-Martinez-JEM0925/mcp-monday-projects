package mcpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcpserver "github.com/jersonmartinez/mcp-monday-projects/internal/mcpserver"
	"github.com/jersonmartinez/mcp-monday-projects/internal/monday"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHTTPHandlerHealthEndpoints(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	handler := mcpserver.NewHTTPHandler(server, "/mcp")
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	for _, path := range []string{"/healthz", "/readyz"} {
		response, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		var body map[string]string
		decodeErr := json.NewDecoder(response.Body).Decode(&body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK || decodeErr != nil || body["status"] != "ok" {
			t.Fatalf("GET %s: status=%d body=%v decode=%v", path, response.StatusCode, body, decodeErr)
		}
	}
}

func TestHTTPHandlerInitializeAndListTools(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "ping", Description: "test tool"},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, struct{}, error) {
			return nil, struct{}{}, nil
		})
	ts := httptest.NewServer(mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{Mode: "request"}))
	t.Cleanup(ts.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   ts.URL + "/mcp",
		HTTPClient: &http.Client{Transport: &headerRoundTripper{token: "monday_user"}},
	}, nil)
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	if len(result.Tools) != 1 || result.Tools[0].Name != "ping" {
		t.Fatalf("tools = %+v, want ping", result.Tools)
	}
}

func TestHTTPHandlerRejectsMissingBearer(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	handler := mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{
		Mode:                 "request",
		AllowedTokenPrefixes: []string{"monday_"},
	})
	for _, authorization := range []string{"", "Basic value", "Bearer"} {
		request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		request.Header.Set("Authorization", authorization)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized || recorder.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("authorization=%q status=%d headers=%v", authorization, recorder.Code, recorder.Header())
		}
		if body := recorder.Body.String(); body != "{\"error\":\"unauthorized\"}\n" {
			t.Fatalf("authorization=%q body=%q", authorization, body)
		}
	}
}

func TestHTTPHandlerRejectsWrongKeyAndPrefix(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	handler := mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{
		Mode:                 "request",
		AllowedTokenPrefixes: []string{"monday_"},
		ClientKey:            "client-secret",
	})
	for name, key := range map[string]string{"wrong key": "wrong", "right key": "client-secret"} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			request.Header.Set("Authorization", "Bearer ghp_classic")
			request.Header.Set("X-MCP-Client-Key", key)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d, want 401", recorder.Code)
			}
		})
	}
}

func TestHTTPHandlerRequestBearerInitializes(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "ping", Description: "test tool"},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, struct{}, error) {
			return nil, struct{}{}, nil
		})
	ts := httptest.NewServer(mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{
		Mode: "request", AllowedTokenPrefixes: []string{"monday_"},
	}))
	t.Cleanup(ts.Close)

	httpClient := &http.Client{}
	transport := &mcp.StreamableClientTransport{Endpoint: ts.URL + "/mcp", HTTPClient: httpClient}
	transportHeaderClient := &headerRoundTripper{base: httpClient.Transport, token: "monday_user"}
	transport.HTTPClient = &http.Client{Transport: transportHeaderClient}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	result, err := session.ListTools(context.Background(), nil)
	if err != nil || len(result.Tools) != 1 {
		t.Fatalf("ListTools() result=%+v error=%v", result, err)
	}
}

func TestHTTPHandlerRateLimitsPerBearerToken(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	handler := mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{
		Mode: "request", RateLimitRPM: 1,
	})
	for index, want := range []int{http.StatusBadRequest, http.StatusTooManyRequests} {
		request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		request.Header.Set("Authorization", "Bearer monday_user")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if index == 0 && recorder.Code == http.StatusTooManyRequests {
			t.Fatalf("first request unexpectedly rate limited: %d", recorder.Code)
		}
		if index == 1 && recorder.Code != want {
			t.Fatalf("second request status=%d, want %d", recorder.Code, want)
		}
	}
}

func TestHTTPHandlerRejectsOversizedDeclaredBody(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	handler := mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{
		Mode: "request", MaxRequestBytes: 8,
	})
	request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("0123456789"))
	request.Header.Set("Authorization", "Bearer monday_user")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d, want %d", recorder.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestHTTPHandlerRequireTLS(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	handler := mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{
		Mode: "request", RequireTLS: true,
	})
	request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	request.Header.Set("Authorization", "Bearer monday_user")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUpgradeRequired {
		t.Fatalf("plaintext status=%d, want %d", recorder.Code, http.StatusUpgradeRequired)
	}

	proxied := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	proxied.Header.Set("Authorization", "Bearer monday_user")
	proxied.Header.Set("X-Forwarded-Proto", "https")
	proxiedRecorder := httptest.NewRecorder()
	handler.ServeHTTP(proxiedRecorder, proxied)
	if proxiedRecorder.Code == http.StatusUpgradeRequired {
		t.Fatal("forwarded HTTPS request was rejected")
	}
}

func TestHTTPHandlerBearerValidationIsCached(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	validations := 0
	handler := mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{
		Mode: "request", ValidateBearer: true,
		TokenValidator: func(_ context.Context, token string) error {
			validations++
			if token == "bad" {
				return context.DeadlineExceeded
			}
			if token == "circuit" {
				return monday.ErrCircuitOpen
			}
			return nil
		},
	})
	for index := 0; index < 2; index++ {
		request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		request.Header.Set("Authorization", "Bearer good")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code == http.StatusUnauthorized || recorder.Code == http.StatusServiceUnavailable {
			t.Fatalf("valid bearer rejected with %d", recorder.Code)
		}
	}
	if validations != 1 {
		t.Fatalf("validations=%d, want cached single validation", validations)
	}

	bad := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	bad.Header.Set("Authorization", "Bearer bad")
	badRecorder := httptest.NewRecorder()
	handler.ServeHTTP(badRecorder, bad)
	if badRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("invalid bearer status=%d, want 401", badRecorder.Code)
	}

	circuit := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	circuit.Header.Set("Authorization", "Bearer circuit")
	circuitRecorder := httptest.NewRecorder()
	handler.ServeHTTP(circuitRecorder, circuit)
	if circuitRecorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("circuit-open bearer validation status=%d, want 503", circuitRecorder.Code)
	}
}

type headerRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (r *headerRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer "+r.token)
	base := r.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

func TestHTTPHandlerFailsClosedWithoutClientAuth(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	cases := map[string]mcpserver.HTTPAuthOptions{
		"zero options":          {},
		"env without opt-in":    {Mode: "env", ClientKey: "client-secret"},
		"shared token no key":   {Mode: "env", AllowSharedToken: true},
		"unknown mode with key": {Mode: "other", ClientKey: "client-secret"},
	}
	for name, options := range cases {
		t.Run(name, func(t *testing.T) {
			handler := mcpserver.NewHTTPHandler(server, "/mcp", options)
			request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}"))
			request.Header.Set("X-MCP-Client-Key", "client-secret")
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d, want 401", recorder.Code)
			}
		})
	}
}

func TestHTTPHandlerSharedTokenRequiresClientKey(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	handler := mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{
		Mode: "env", AllowSharedToken: true, ClientKey: "client-secret", MaxRequestBytes: 8,
	})
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}")))
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing key status=%d, want 401", missing.Code)
	}
	oversized := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("0123456789"))
	oversized.Header.Set("X-MCP-Client-Key", "client-secret")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, oversized)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized status=%d, want 413 (body cap applies in env mode)", recorder.Code)
	}
}

func TestHTTPHandlerRateLimitIgnoresClientPort(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	handler := mcpserver.NewHTTPHandler(server, "/mcp", mcpserver.HTTPAuthOptions{
		Mode: "env", AllowSharedToken: true, ClientKey: "client-secret", RateLimitRPM: 1,
	})
	var last int
	for _, addr := range []string{"192.0.2.1:1111", "192.0.2.1:2222"} {
		request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		request.RemoteAddr = addr
		request.Header.Set("X-MCP-Client-Key", "client-secret")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		last = recorder.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("second connection from the same host status=%d, want 429", last)
	}
}
