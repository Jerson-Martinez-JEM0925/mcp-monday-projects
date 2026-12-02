package oauth

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// tokenServer is a fake token endpoint that counts exchanges.
func tokenServer(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"access_token":"access","refresh_token":"refresh","token_type":"Bearer","scope":"me:read boards:read","region":"use1","expires_in":3600}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func flowFor(t *testing.T, tokenURL, redirect string) *flow {
	t.Helper()
	c := Config{ClientID: "client", ClientSecret: "secret", RedirectURI: redirect, TokenFile: filepath.Join(t.TempDir(), "oauth.json"),
		AuthorizeURL: defaultAuthorizeURL, TokenURL: tokenURL, HTTPClient: http.DefaultClient, CallbackTimeout: time.Minute}
	f, err := newFlow(c)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func get(t *testing.T, h http.Handler, method, host, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestValidateListenAddr(t *testing.T) {
	ok := []struct {
		addr      string
		container bool
	}{{"127.0.0.1:8765", false}, {"localhost:8765", false}, {"[::1]:8765", false}, {"0.0.0.0:8765", true}, {"[::]:8765", true}}
	for _, c := range ok {
		if err := validateListenAddr(c.addr, c.container); err != nil {
			t.Errorf("%s container=%t: %v", c.addr, c.container, err)
		}
	}
	bad := []struct {
		addr      string
		container bool
	}{{"0.0.0.0:8765", false}, {"192.168.1.10:8765", true}, {"example.com:8765", true}, {"127.0.0.1", false}, {"127.0.0.1:0", false}, {"127.0.0.1:70000", false}}
	for _, c := range bad {
		if err := validateListenAddr(c.addr, c.container); err == nil {
			t.Errorf("%s container=%t accepted", c.addr, c.container)
		}
	}
	if err := validateListenAddr("0.0.0.0:8765", false); err == nil || !strings.Contains(err.Error(), "-p 127.0.0.1:8765:8765") {
		t.Errorf("every-interface error must explain the loopback publish: %v", err)
	}
}

func TestNewFlowRejectsNonLoopbackRedirect(t *testing.T) {
	for _, redirect := range []string{"https://example.com/cb", "http://10.0.0.5:8765/cb", "ftp://127.0.0.1/cb", "::not a url"} {
		if _, err := newFlow(Config{RedirectURI: redirect}); err == nil {
			t.Errorf("%q accepted", redirect)
		}
	}
}

func TestSameLoopbackHost(t *testing.T) {
	if !sameLoopbackHost("localhost:8765", "127.0.0.1:8765") || !sameLoopbackHost("127.0.0.1:8765", "127.0.0.1:8765") {
		t.Fatal("loopback aliases must match")
	}
	for _, host := range []string{"127.0.0.1:9999", "evil.example:8765", "192.168.0.2:8765"} {
		if sameLoopbackHost(host, "127.0.0.1:8765") {
			t.Errorf("%s matched", host)
		}
	}
}

func TestLandingPageSecurityHeadersAndLink(t *testing.T) {
	f := flowFor(t, "https://auth.example/token", defaultRedirectURI)
	rec := get(t, newCallbackHandler(f), http.MethodGet, "127.0.0.1:8765", "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	h := rec.Header()
	for key, want := range map[string]string{
		"X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
		"Cache-Control": "no-store", "Cross-Origin-Opener-Policy": "same-origin",
	} {
		if h.Get(key) != want {
			t.Errorf("%s = %q, want %q", key, h.Get(key), want)
		}
	}
	csp := h.Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, pageStyleHash) || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("CSP = %q", csp)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Continue to monday.com") || !strings.Contains(body, "code_challenge_method=S256") {
		t.Fatalf("landing page lacks the authorization link: %s", body)
	}
	if strings.Contains(body, "secret") || strings.Contains(body, f.verifier) {
		t.Fatal("landing page leaks the client secret or PKCE verifier")
	}
}

func TestHandlerRejectsWrongHostMethodAndPath(t *testing.T) {
	f := flowFor(t, "https://auth.example/token", defaultRedirectURI)
	h := newCallbackHandler(f)
	if rec := get(t, h, http.MethodGet, "evil.example:8765", "/"); rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("wrong host: %d", rec.Code)
	}
	if rec := get(t, h, http.MethodPost, "127.0.0.1:8765", "/oauth/callback"); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST: %d allow=%q", rec.Code, rec.Header().Get("Allow"))
	}
	if rec := get(t, h, http.MethodGet, "127.0.0.1:8765", "/other"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown path: %d", rec.Code)
	}
}

func TestCallbackStateMismatchDoesNotAbortLogin(t *testing.T) {
	var calls atomic.Int32
	srv := tokenServer(t, &calls)
	f := flowFor(t, srv.URL, defaultRedirectURI)
	h := newCallbackHandler(f)
	if rec := get(t, h, http.MethodGet, "127.0.0.1:8765", "/oauth/callback?state=forged&code=x"); rec.Code != http.StatusBadRequest {
		t.Fatalf("forged state: %d", rec.Code)
	}
	if calls.Load() != 0 {
		t.Fatal("a forged state must not reach the token endpoint")
	}
	q := url.Values{"state": {f.state}, "code": {"good"}, "iss": {"https://auth.monday.com"}}
	if rec := get(t, h, http.MethodGet, "127.0.0.1:8765", "/oauth/callback?"+q.Encode()); rec.Code != http.StatusOK {
		t.Fatalf("valid callback after forged one: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case tok := <-h.result:
		if tok.AccessToken != "access" {
			t.Fatalf("token %+v", tok)
		}
	default:
		t.Fatal("no token delivered")
	}
	info, err := os.Stat(f.cfg.TokenFile)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("token file: %v %v", info, err)
	}
	if rec := get(t, h, http.MethodGet, "127.0.0.1:8765", "/oauth/callback?"+q.Encode()); rec.Code != http.StatusGone {
		t.Fatalf("replay after completion: %d", rec.Code)
	}
	if calls.Load() != 1 {
		t.Fatalf("token endpoint called %d times", calls.Load())
	}
	if rec := get(t, h, http.MethodGet, "127.0.0.1:8765", "/"); rec.Code != http.StatusGone {
		t.Fatalf("landing after completion: %d", rec.Code)
	}
}

func TestCallbackDeniedAndIssuerMismatch(t *testing.T) {
	var calls atomic.Int32
	srv := tokenServer(t, &calls)
	for name, q := range map[string]func(*flow) url.Values{
		"denied": func(f *flow) url.Values { return url.Values{"state": {f.state}, "error": {"access_denied"}} },
		"issuer": func(f *flow) url.Values {
			return url.Values{"state": {f.state}, "code": {"c"}, "iss": {"https://evil.example"}}
		},
		"no code": func(f *flow) url.Values { return url.Values{"state": {f.state}} },
	} {
		f := flowFor(t, srv.URL, defaultRedirectURI)
		h := newCallbackHandler(f)
		rec := get(t, h, http.MethodGet, "localhost:8765", "/oauth/callback?"+q(f).Encode())
		if rec.Code != http.StatusBadGateway {
			t.Errorf("%s: status %d", name, rec.Code)
		}
		select {
		case err := <-h.failed:
			if name == "denied" && !strings.Contains(err.Error(), "access_denied") {
				t.Errorf("denied error: %v", err)
			}
		default:
			t.Errorf("%s: no failure delivered", name)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("token endpoint called %d times", calls.Load())
	}
}

func TestManualLoginExchangesPastedURL(t *testing.T) {
	var calls atomic.Int32
	srv := tokenServer(t, &calls)
	f := flowFor(t, srv.URL, defaultRedirectURI)
	q := url.Values{"state": {f.state}, "code": {"pasted"}, "status": {"success"}}
	in := strings.NewReader("  http://127.0.0.1:8765/oauth/callback?" + q.Encode() + "\n")
	var out bytes.Buffer
	tok, err := f.manual(context.Background(), LoginOptions{In: in, Out: &out})
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "access" || calls.Load() != 1 {
		t.Fatalf("token %+v calls %d", tok, calls.Load())
	}
	if !strings.Contains(out.String(), "code_challenge=") || !strings.Contains(out.String(), "paste") {
		t.Fatalf("manual instructions missing: %s", out.String())
	}
}

func TestManualLoginRejectsBadInput(t *testing.T) {
	var calls atomic.Int32
	srv := tokenServer(t, &calls)
	cases := map[string]string{
		"other host":  "https://evil.example/oauth/callback?state=%s&code=x\n",
		"other path":  "http://127.0.0.1:8765/elsewhere?state=%s&code=x\n",
		"other port":  "http://127.0.0.1:9999/oauth/callback?state=%s&code=x\n",
		"wrong state": "http://127.0.0.1:8765/oauth/callback?state=forged%.0s&code=x\n",
		"empty":       "%.0s",
		"too long":    "http://127.0.0.1:8765/oauth/callback?state=%s&code=" + strings.Repeat("a", maxPastedURLBytes) + "\n",
	}
	for name, tpl := range cases {
		f := flowFor(t, srv.URL, defaultRedirectURI)
		input := strings.Replace(tpl, "%s", f.state, 1)
		input = strings.Replace(input, "%.0s", "", 1)
		if _, err := f.manual(context.Background(), LoginOptions{In: strings.NewReader(input), Out: io.Discard}); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("token endpoint called %d times", calls.Load())
	}
}

func TestManualLoginTimesOut(t *testing.T) {
	f := flowFor(t, "https://auth.example/token", defaultRedirectURI)
	reader, writer := io.Pipe()
	defer writer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := f.manual(ctx, LoginOptions{In: reader, Out: io.Discard}); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v", err)
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestServeEndToEnd(t *testing.T) {
	var calls atomic.Int32
	srv := tokenServer(t, &calls)
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(probe.Addr().(*net.TCPAddr).Port)
	probe.Close()
	redirect := "http://127.0.0.1:" + port + "/oauth/callback"
	c := Config{ClientID: "client", ClientSecret: "secret", RedirectURI: redirect, TokenFile: filepath.Join(t.TempDir(), "oauth.json"),
		AuthorizeURL: defaultAuthorizeURL, TokenURL: srv.URL, HTTPClient: http.DefaultClient, CallbackTimeout: 10 * time.Second}
	out := &lockedBuffer{}
	done := make(chan error, 1)
	go func() {
		_, err := LoginWithOptions(context.Background(), c, LoginOptions{Out: out, In: strings.NewReader("")})
		done <- err
	}()
	var state string
	deadline := time.Now().Add(5 * time.Second)
	for state == "" && time.Now().Before(deadline) {
		if i := strings.Index(out.String(), "&state="); i >= 0 {
			rest := out.String()[i+len("&state="):]
			if j := strings.IndexAny(rest, "&\n"); j > 0 {
				state = rest[:j]
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if state == "" {
		t.Fatalf("no authorization URL printed: %s", out.String())
	}
	if !strings.Contains(out.String(), "http://127.0.0.1:"+port+"/") {
		t.Fatalf("local page not announced: %s", out.String())
	}
	resp, err := http.Get(redirect + "?state=" + url.QueryEscape(state) + "&code=abc")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("callback status %d", resp.StatusCode)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := LoadToken(c.TokenFile); err != nil {
		t.Fatal(err)
	}
}

func TestServeRejectsEveryInterfaceWithoutOptIn(t *testing.T) {
	c := Config{RedirectURI: defaultRedirectURI, ListenAddr: "0.0.0.0:8765", TokenFile: filepath.Join(t.TempDir(), "t.json"), CallbackTimeout: time.Minute}
	_, err := LoginWithOptions(context.Background(), c, LoginOptions{Out: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "MCP_OAUTH_CONTAINER_LISTEN") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigFromEnvListenAndHTTPSEndpoints(t *testing.T) {
	base := map[string]string{"MCP_OAUTH_CLIENT_ID": "c", "MCP_OAUTH_CLIENT_SECRET": "s", "MCP_OAUTH_TOKEN_FILE": "/tmp/t.json"}
	load := func(extra map[string]string) (Config, error) {
		return ConfigFromEnv(func(k string) string {
			if v, ok := extra[k]; ok {
				return v
			}
			return base[k]
		})
	}
	cfg, err := load(map[string]string{"MCP_OAUTH_LISTEN_ADDR": "0.0.0.0:8765", "MCP_OAUTH_CONTAINER_LISTEN": "true"})
	if err != nil || cfg.ListenAddr != "0.0.0.0:8765" || !cfg.ContainerListen {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
	if _, err := load(map[string]string{"MCP_OAUTH_CONTAINER_LISTEN": "maybe"}); err == nil {
		t.Fatal("invalid boolean accepted")
	}
	for _, key := range []string{"MCP_OAUTH_AUTHORIZE_URL", "MCP_OAUTH_TOKEN_URL", "MCP_OAUTH_REVOCATION_URL"} {
		if _, err := load(map[string]string{key: "http://auth.example/x"}); err == nil {
			t.Errorf("%s accepted plain http", key)
		}
	}
}

func TestRefreshSkipsWhenDirectoryIsNotWritable(t *testing.T) {
	var calls atomic.Int32
	srv := tokenServer(t, &calls)
	dir := t.TempDir()
	c := Config{ClientID: "c", ClientSecret: "s", TokenFile: filepath.Join(dir, "oauth.json"), TokenURL: srv.URL, HTTPClient: http.DefaultClient}
	if err := saveToken(c.TokenFile, Token{AccessToken: "old", RefreshToken: "r", ExpiresAt: time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	orig := writableDir
	writableDir = func(string) error { return errors.New("read-only file system") }
	defer func() { writableDir = orig }()
	if _, err := RefreshFileWithin(context.Background(), c, time.Hour); err == nil || !strings.Contains(err.Error(), "not writable") {
		t.Fatalf("err = %v", err)
	}
	if calls.Load() != 0 {
		t.Fatal("refresh must not consume the refresh token when the result cannot be stored")
	}
}
