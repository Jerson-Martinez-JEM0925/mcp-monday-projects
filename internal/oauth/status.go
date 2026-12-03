package oauth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	defaultRefreshWindow = time.Hour
	minRefreshWindow     = time.Minute
	maxRefreshWindow     = 23 * time.Hour
)

// Status is token metadata safe to show: it never carries token values.
type Status struct {
	Authorized       bool      `json:"authorized"`
	ExpiresAt        time.Time `json:"expires_at,omitzero"`
	Expired          bool      `json:"expired"`
	ExpiresInSeconds int64     `json:"expires_in_seconds"`
	RefreshTokenSet  bool      `json:"refresh_token_present"`
	Scopes           []string  `json:"scopes,omitempty"`
	Region           string    `json:"region,omitempty"`
	Error            string    `json:"error,omitempty"`
}

// TokenStatus reads the token file and reports its metadata at now.
func TokenStatus(path string, now time.Time) Status {
	token, err := LoadToken(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Status{Error: "OAuth token file not found; run the oauth login command"}
		}
		return Status{Error: err.Error()}
	}
	st := Status{Authorized: true, ExpiresAt: token.ExpiresAt, RefreshTokenSet: token.RefreshToken != "", Region: token.Region}
	if token.Scope != "" {
		st.Scopes = strings.Fields(token.Scope)
	}
	if !token.ExpiresAt.IsZero() {
		st.ExpiresInSeconds = int64(token.ExpiresAt.Sub(now).Seconds())
		st.Expired = !now.Before(token.ExpiresAt)
		if st.ExpiresInSeconds < 0 {
			st.ExpiresInSeconds = 0
		}
	}
	return st
}

// RefreshOnStartup refreshes the OAuth token file before a server starts,
// when the file is the credential in use and it expires within
// MCP_OAUTH_REFRESH_WINDOW (default 1h). It returns whether a refresh
// happened. Missing client credentials make it a no-op: the server then
// uses the stored token as is.
func RefreshOnStartup(ctx context.Context, getenv func(string) string) (bool, error) {
	if strings.TrimSpace(getenv("MCP_OAUTH_TOKEN_FILE")) == "" {
		return false, nil
	}
	tokenVar := strings.TrimSpace(getenv("MONDAY_API_TOKEN_ENV"))
	if tokenVar == "" {
		tokenVar = "MONDAY_API_TOKEN"
	}
	if strings.TrimSpace(getenv(tokenVar)) != "" {
		return false, nil // an API token wins over the OAuth file
	}
	if strings.TrimSpace(getenv("MCP_OAUTH_CLIENT_ID")) == "" || strings.TrimSpace(getenv("MCP_OAUTH_CLIENT_SECRET")) == "" {
		return false, nil
	}
	window := defaultRefreshWindow
	if raw := strings.TrimSpace(getenv("MCP_OAUTH_REFRESH_WINDOW")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < minRefreshWindow || d > maxRefreshWindow {
			return false, fmt.Errorf("MCP_OAUTH_REFRESH_WINDOW must be a duration between %s and %s", minRefreshWindow, maxRefreshWindow)
		}
		window = d
	}
	cfg, err := ConfigFromEnv(getenv)
	if err != nil {
		return false, err
	}
	before, err := LoadToken(cfg.TokenFile)
	if err != nil {
		return false, err
	}
	after, err := RefreshFileWithin(ctx, cfg, window)
	if err != nil {
		return false, err
	}
	return after.AccessToken != before.AccessToken, nil
}
