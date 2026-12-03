package mcpserver

import (
	"context"
	"time"

	"github.com/jersonmartinez/mcp-monday-projects/internal/config"
	"github.com/jersonmartinez/mcp-monday-projects/internal/oauth"
)

// OAuthStatusOutput reports the credential source and OAuth token metadata.
// It never contains a token value or the client secret.
type OAuthStatusOutput struct {
	TokenSource string        `json:"token_source" jsonschema:"api_token, oauth_token_file, or request_bearer"`
	OAuth       *oauth.Status `json:"oauth,omitempty" jsonschema:"OAuth token metadata when the token file is the credential in use"`
	// Guidance is a short next step when the credential needs attention.
	Guidance string `json:"guidance,omitempty"`
}

// refreshSoon is the window in which oauth_status recommends a refresh.
const refreshSoon = time.Hour

func addAuthStatusTool(r *registry, options Options) {
	add(r, ToolSpec{Name: "oauth_status", Category: CatDiagnostics, Title: "Credential status", ReadOnly: true,
		Description: "Report which credential this server uses (API token, per-user OAuth token file, or per-request bearer) and, for OAuth, its expiry, scopes and region. Never returns token values; read the file only, no network call."},
		func(_ context.Context, _ struct{}) (OAuthStatusOutput, error) {
			return oauthStatus(options, time.Now()), nil
		})
}

func oauthStatus(options Options, now time.Time) OAuthStatusOutput {
	source := options.TokenSource
	if source == "" {
		source = config.TokenSourceAPIToken
	}
	out := OAuthStatusOutput{TokenSource: source}
	if source != config.TokenSourceOAuthFile || options.OAuthTokenFile == "" {
		return out
	}
	st := oauth.TokenStatus(options.OAuthTokenFile, now)
	out.OAuth = &st
	switch {
	case !st.Authorized:
		out.Guidance = "Run `mcp-monday-oauth login` to authorize again."
	case st.Expired:
		out.Guidance = "The token expired: run `mcp-monday-oauth refresh` and restart the server."
	case st.ExpiresInSeconds < int64(refreshSoon.Seconds()):
		out.Guidance = "The token expires within an hour: run `mcp-monday-oauth refresh` or restart the server to refresh it on startup."
	}
	return out
}
