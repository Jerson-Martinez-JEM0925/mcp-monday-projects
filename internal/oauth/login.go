package oauth

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxPastedURLBytes bounds the redirect URL accepted in manual mode.
const maxPastedURLBytes = 8 << 10

// LoginOptions selects how the authorization callback reaches the CLI.
type LoginOptions struct {
	// Manual skips the local listener: the user pastes the redirected URL.
	// Use it when the browser runs on another machine than the CLI.
	Manual bool
	// OpenBrowser tries to open the local login page automatically.
	OpenBrowser bool
	// In and Out are the terminal streams (stdin/stdout by default).
	In  io.Reader
	Out io.Writer
}

// flow is one authorization attempt: a fresh state and PKCE verifier.
type flow struct {
	cfg      Config
	state    string
	verifier string
	redirect *url.URL
	deadline time.Time
}

// Login runs the interactive flow with a local callback listener.
func Login(ctx context.Context, c Config) (Token, error) {
	return LoginWithOptions(ctx, c, LoginOptions{OpenBrowser: true, In: os.Stdin, Out: os.Stdout})
}

// LoginWithOptions runs the flow in listener or manual mode and stores the
// token pair with mode 0600. The client secret is never written.
func LoginWithOptions(ctx context.Context, c Config, o LoginOptions) (Token, error) {
	if o.In == nil {
		o.In = os.Stdin
	}
	if o.Out == nil {
		o.Out = os.Stdout
	}
	f, err := newFlow(c)
	if err != nil {
		return Token{}, err
	}
	ctx, cancel := context.WithDeadline(ctx, f.deadline)
	defer cancel()
	if o.Manual {
		return f.manual(ctx, o)
	}
	return f.serve(ctx, o)
}

func newFlow(c Config) (*flow, error) {
	u, err := url.Parse(c.RedirectURI)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" {
		return nil, errors.New("MCP_OAUTH_REDIRECT_URI must be an http:// loopback URL")
	}
	if !isLoopbackHost(u.Hostname()) {
		return nil, errors.New("oauth login only accepts a loopback redirect URI (127.0.0.1, ::1 or localhost)")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	state, err := randomURLSafe(24)
	if err != nil {
		return nil, err
	}
	verifier, err := randomURLSafe(48)
	if err != nil {
		return nil, err
	}
	return &flow{cfg: c, state: state, verifier: verifier, redirect: u, deadline: time.Now().Add(c.callbackTimeout())}, nil
}

func (f *flow) authorizationURL() string { return f.cfg.authorizationURL(f.state, f.verifier) }

// expectedIssuer is the scheme and host of the authorization endpoint.
func (f *flow) expectedIssuer() string {
	u, err := url.Parse(f.cfg.AuthorizeURL)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// complete validates the callback parameters and exchanges the code once.
func (f *flow) complete(ctx context.Context, q url.Values) (Token, error) {
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(f.state)) != 1 {
		return Token{}, errStateMismatch
	}
	if code := q.Get("error"); code != "" {
		if oauthErrorCode.MatchString(code) {
			return Token{}, fmt.Errorf("OAuth authorization denied (%s)", code)
		}
		return Token{}, errors.New("OAuth authorization denied")
	}
	if iss := q.Get("iss"); iss != "" && iss != f.expectedIssuer() {
		return Token{}, errors.New("OAuth callback issuer does not match the authorization server")
	}
	code := q.Get("code")
	if code == "" {
		return Token{}, errors.New("OAuth callback has no authorization code")
	}
	token, err := Exchange(ctx, f.cfg, code, f.verifier)
	if err != nil {
		return Token{}, err
	}
	if err := saveToken(f.cfg.TokenFile, token); err != nil {
		return Token{}, fmt.Errorf("store OAuth token: %w", err)
	}
	return token, nil
}

var errStateMismatch = errors.New("OAuth state mismatch")

// manual prints the authorization URL and reads the redirected URL from In.
func (f *flow) manual(ctx context.Context, o LoginOptions) (Token, error) {
	fmt.Fprintf(o.Out, "Open this URL in your browser and approve the app:\n%s\n\n", f.authorizationURL())
	fmt.Fprintf(o.Out, "The browser will then try to open %s and may show a connection error.\n", f.redirect.String())
	fmt.Fprintf(o.Out, "Copy the full URL from the address bar and paste it here (valid until %s):\n", f.deadline.Format(time.Kitchen))
	lines := make(chan string, 1)
	readErr := make(chan error, 1)
	go func() {
		line, err := readBoundedLine(o.In, maxPastedURLBytes)
		if err != nil {
			readErr <- err
			return
		}
		lines <- line
	}()
	select {
	case <-ctx.Done():
		return Token{}, timeoutError(ctx)
	case err := <-readErr:
		return Token{}, err
	case line := <-lines:
		q, err := f.parsePastedURL(line)
		if err != nil {
			return Token{}, err
		}
		return f.complete(ctx, q)
	}
}

func (f *flow) parsePastedURL(raw string) (url.Values, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, errors.New("the pasted text is not a URL")
	}
	path := u.Path
	if path == "" {
		path = "/"
	}
	if u.Scheme != f.redirect.Scheme || !sameLoopbackHost(u.Host, f.redirect.Host) || path != f.redirect.Path {
		return nil, fmt.Errorf("the pasted URL must start with %s", f.redirect.String())
	}
	return u.Query(), nil
}

func readBoundedLine(r io.Reader, limit int) (string, error) {
	reader := bufio.NewReaderSize(io.LimitReader(r, int64(limit)+1), 4096)
	line, err := reader.ReadString('\n')
	if len(line) > limit {
		return "", fmt.Errorf("the pasted URL is longer than %d bytes", limit)
	}
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", errors.New("no redirect URL was pasted")
	}
	return strings.TrimSpace(line), nil
}

// serve runs the loopback listener with the local login page and callback.
func (f *flow) serve(ctx context.Context, o LoginOptions) (Token, error) {
	address := f.cfg.ListenAddr
	if address == "" {
		address = f.redirect.Host
	}
	if err := validateListenAddr(address, f.cfg.ContainerListen); err != nil {
		return Token{}, err
	}
	listener, err := netListen(address)
	if err != nil {
		return Token{}, err
	}
	h := newCallbackHandler(f)
	server := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second}
	go func() { _ = server.Serve(listener) }()
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	page := f.redirect.Scheme + "://" + f.redirect.Host + "/"
	opened := o.OpenBrowser && openBrowser(page) == nil
	if !opened {
		fmt.Fprintf(o.Out, "Open the local login page in your browser:\n%s\n\nor go straight to monday.com:\n%s\n", page, f.authorizationURL())
	}
	fmt.Fprintf(o.Out, "Waiting for the authorization callback until %s.\n", f.deadline.Format(time.Kitchen))
	select {
	case token := <-h.result:
		return token, nil
	case err := <-h.failed:
		return Token{}, err
	case <-ctx.Done():
		return Token{}, timeoutError(ctx)
	}
}

func timeoutError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("OAuth callback timed out")
	}
	return ctx.Err()
}

// validateListenAddr accepts loopback addresses. Every-interface addresses
// (0.0.0.0, ::) are accepted only with containerListen, for a container whose
// port is published on the host loopback (-p 127.0.0.1:PORT:PORT).
func validateListenAddr(address string, containerListen bool) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("MCP_OAUTH_LISTEN_ADDR must be host:port: %w", err)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return errors.New("MCP_OAUTH_LISTEN_ADDR has an invalid port")
	}
	if isLoopbackHost(host) {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		if containerListen {
			return nil
		}
		return fmt.Errorf("MCP_OAUTH_LISTEN_ADDR %s listens on every interface; set MCP_OAUTH_CONTAINER_LISTEN=true only inside a container whose port is published on the host loopback (-p 127.0.0.1:%s:%s)", address, port, port)
	}
	return errors.New("MCP_OAUTH_LISTEN_ADDR must be a loopback address (or 0.0.0.0/:: inside a container)")
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// sameLoopbackHost compares host:port values, treating loopback names alike.
func sameLoopbackHost(got, want string) bool {
	gh, gp, err1 := net.SplitHostPort(got)
	wh, wp, err2 := net.SplitHostPort(want)
	if err1 != nil || err2 != nil {
		return strings.EqualFold(got, want)
	}
	return gp == wp && isLoopbackHost(gh) && isLoopbackHost(wh)
}

// callbackHandler serves the local login page and the OAuth callback.
type callbackHandler struct {
	f      *flow
	mu     sync.Mutex
	done   bool
	result chan Token
	failed chan error
}

func newCallbackHandler(f *flow) *callbackHandler {
	return &callbackHandler{f: f, result: make(chan Token, 1), failed: make(chan error, 1)}
}

func (h *callbackHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		renderPage(w, http.StatusMethodNotAllowed, page{Title: "Method not allowed", Message: "Only GET requests are accepted.", Tone: "error"})
		return
	}
	// DNS-rebinding guard: only the loopback host:port of the redirect URI.
	if !sameLoopbackHost(r.Host, h.f.redirect.Host) {
		renderPage(w, http.StatusMisdirectedRequest, page{Title: "Wrong host", Message: "Open this page through the loopback address of the redirect URI.", Tone: "error"})
		return
	}
	switch r.URL.Path {
	case h.f.redirect.Path:
		h.callback(w, r)
	case "/":
		h.landing(w)
	default:
		renderPage(w, http.StatusNotFound, page{Title: "Not found", Message: "This page does not exist.", Tone: "error"})
	}
}

func (h *callbackHandler) landing(w http.ResponseWriter) {
	h.mu.Lock()
	done := h.done
	h.mu.Unlock()
	if done {
		renderPage(w, http.StatusGone, page{Title: "Already completed", Message: "This authorization already finished. Run the login command again to start a new one.", Tone: "info"})
		return
	}
	renderPage(w, http.StatusOK, page{
		Title:   "Authorize monday.com",
		Message: "Approve the app in monday.com. You will come back here automatically.",
		Action:  h.f.authorizationURL(),
		Expires: h.f.deadline.Format(time.Kitchen),
		Tone:    "info",
	})
}

func (h *callbackHandler) callback(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.done {
		renderPage(w, http.StatusGone, page{Title: "Already completed", Message: "This authorization already finished. You can close this tab.", Tone: "info"})
		return
	}
	token, err := h.f.complete(r.Context(), r.URL.Query())
	if errors.Is(err, errStateMismatch) {
		// A stray or forged request must not cancel the user's login.
		renderPage(w, http.StatusBadRequest, page{Title: "Invalid request", Message: "The state parameter does not match this login. Start again from the login command.", Tone: "error"})
		return
	}
	h.done = true
	if err != nil {
		h.failed <- err
		renderPage(w, http.StatusBadGateway, page{Title: "Authorization failed", Message: safeMessage(err), Tone: "error"})
		return
	}
	h.result <- token
	renderPage(w, http.StatusOK, page{Title: "Authorization complete", Message: "The token was stored. You can close this tab and return to the terminal.", Tone: "ok"})
}

// safeMessage keeps error text short and free of provider-controlled data.
func safeMessage(err error) string {
	msg := err.Error()
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return msg
}

func setSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src '"+pageStyleHash+"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}

type page struct {
	Title   string
	Message string
	Action  string
	Expires string
	Tone    string
}

const pageStyle = `:root{color-scheme:light dark;--bg:#f6f7fb;--card:#fff;--fg:#1f2430;--muted:#5b6275;--ok:#00854d;--err:#c62828;--info:#3157d5;--btn:#3157d5;--btnfg:#fff}
@media (prefers-color-scheme:dark){:root{--bg:#14161c;--card:#1d2029;--fg:#e8eaf0;--muted:#a3a9b8;--ok:#3ccf8e;--err:#ff6b6b;--info:#8ea8ff;--btn:#8ea8ff;--btnfg:#10131a}}
*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--fg);font:16px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
main{width:min(92vw,30rem);background:var(--card);border-radius:14px;padding:2rem;box-shadow:0 8px 30px rgba(0,0,0,.12)}
h1{margin:0 0 .75rem;font-size:1.35rem}.ok h1{color:var(--ok)}.error h1{color:var(--err)}.info h1{color:var(--info)}
p{margin:.5rem 0;color:var(--muted)}a.btn{display:inline-block;margin-top:1rem;padding:.7rem 1.2rem;border-radius:10px;background:var(--btn);color:var(--btnfg);text-decoration:none;font-weight:600}
a.btn:focus-visible{outline:3px solid var(--fg);outline-offset:3px}small{display:block;margin-top:1.25rem;color:var(--muted)}`

var pageStyleHash = func() string {
	sum := sha256.Sum256([]byte(pageStyle))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}()

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="referrer" content="no-referrer"><title>{{.Title}} · mcp-monday-projects</title>
<style>` + pageStyle + `</style></head>
<body><main class="{{.Tone}}" role="main"><h1>{{.Title}}</h1><p>{{.Message}}</p>
{{if .Action}}<a class="btn" href="{{.Action}}" rel="noreferrer">Continue to monday.com</a>{{end}}
{{if .Expires}}<small>This login is valid until {{.Expires}}.</small>{{end}}
<small>mcp-monday-projects · OAuth 2.1 with PKCE</small></main></body></html>`))

func renderPage(w http.ResponseWriter, status int, p page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = pageTemplate.Execute(w, p)
}
