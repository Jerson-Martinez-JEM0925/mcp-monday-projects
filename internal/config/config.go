package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jersonmartinez/mcp-monday-projects/internal/oauth"
)

const defaultAPIURL = "https://api.monday.com/v2"
const defaultAPIVersion = "2026-07"

// Credential sources reported by Config.TokenSource.
const (
	TokenSourceAPIToken  = "api_token"
	TokenSourceOAuthFile = "oauth_token_file"
	TokenSourceRequest   = "request_bearer"
)

// MCP_AUDIT_LOG values.
const (
	AuditOff    = "off"
	AuditStderr = "stderr"
)

// Config contains validated runtime configuration for the MCP server.
type Config struct {
	APIToken string
	// OAuthTokenFile loads a per-user OAuth access token for stdio mode.
	OAuthTokenFile string
	// TokenSource names where the credential comes from (see TokenSource*).
	TokenSource          string
	Transport            string
	HTTPHost             string
	HTTPPort             int
	HTTPPath             string
	AuthMode             string
	AllowSharedToken     bool
	ClientKey            string
	AllowedTokenPrefixes []string
	APIVersion           string
	APIURL               string
	LogLevel             string
	HTTPTimeout          time.Duration
	MaxResponseBytes     int64
	MaxRetries           int
	// ToolProfile narrows the registered catalog for an operator role.
	// Empty/full preserves the complete access-level catalog.
	ToolProfile string
	// MaxRequestBytes bounds one Streamable HTTP request body.
	MaxRequestBytes int64
	// HTTPRateLimitRPM is the per-client Streamable HTTP request budget.
	HTTPRateLimitRPM int
	// AuditLog selects the audit sink: AuditOff (default) or AuditStderr.
	AuditLog string
	// RequireTLS rejects plaintext non-loopback HTTP requests when true.
	RequireTLS bool
	// ValidateBearer enables cached monday validation of request bearer tokens.
	ValidateBearer bool
	// BulkMaxConcurrency bounds independent mutations inside one bulk tool.
	BulkMaxConcurrency int
	// AccessLevel is read, write (default), or full. It decides which tools
	// are registered: read hides every mutation, write exposes create/update/
	// archive, and full also exposes permanent deletes.
	AccessLevel string
	// ReadOnly is true at AccessLevel=read (mutation tools are not registered).
	ReadOnly bool
	// ServerInstructions replaces the built-in MCP server instructions when set.
	ServerInstructions string
	// WriteToolAllowlist restricts registered non-read tools by exact name when set.
	WriteToolAllowlist []string
	// WriteBoardAllowlist restricts mutations to these board IDs when set.
	WriteBoardAllowlist []string
	// WriteWorkspaceAllowlist restricts board/folder creation to these workspaces.
	WriteWorkspaceAllowlist []string
	// WorkspaceID scopes every read and write to one workspace when set.
	WorkspaceID string
	// ReportMaxItems bounds how many items a report loads per board.
	ReportMaxItems int
	// Profile is the active MCP_PROFILE name ("" when none).
	Profile string
}

// Load reads and validates configuration from environment variables and, when
// MCP_PROFILE is set, from that profile file (see profiles.go).
func Load() (Config, error) {
	env, profile, err := loadSource()
	if err != nil {
		return Config{}, err
	}
	cfg, err := env.config()
	if err != nil {
		if profile != "" {
			return Config{}, fmt.Errorf("profile %q: %w", profile, err)
		}
		return Config{}, err
	}
	cfg.Profile = profile
	return cfg, nil
}

func (env source) config() (Config, error) {
	transport := strings.ToLower(strings.TrimSpace(env.valueOrDefault("MCP_TRANSPORT", "stdio")))
	if transport != "stdio" && transport != "streamable-http" {
		return Config{}, fmt.Errorf("MCP_TRANSPORT must be stdio or streamable-http")
	}
	authMode, err := env.parseAuthMode(transport)
	if err != nil {
		return Config{}, err
	}
	allowShared, err := env.parseBool("MCP_ALLOW_SHARED_TOKEN", false)
	if err != nil {
		return Config{}, err
	}
	if transport == "streamable-http" && authMode == "env" && !allowShared {
		return Config{}, fmt.Errorf("streamable-http with MCP_AUTH_MODE=env requires MCP_ALLOW_SHARED_TOKEN=true")
	}

	if transport == "streamable-http" && authMode == "env" && strings.TrimSpace(env.lookup("MCP_CLIENT_KEY")) == "" {
		return Config{}, fmt.Errorf("streamable-http with MCP_AUTH_MODE=env requires MCP_CLIENT_KEY so every caller is authenticated; use MCP_AUTH_MODE=request for per-user tokens")
	}

	var token string
	tokenSource := TokenSourceRequest
	oauthTokenFile := strings.TrimSpace(env.get("MCP_OAUTH_TOKEN_FILE"))
	if authMode == "env" {
		tokenSource = TokenSourceAPIToken
		token, err = env.token()
		if err != nil && oauthTokenFile == "" {
			return Config{}, err
		}
		if token == "" && oauthTokenFile != "" {
			tokenSource = TokenSourceOAuthFile
			token, err = oauth.LoadAccessTokenFile(oauthTokenFile)
			if err != nil {
				return Config{}, fmt.Errorf("OAuth token file: %w", err)
			}
		}
	}

	host := env.valueOrDefault("MCP_HTTP_HOST", "127.0.0.1")
	port, err := env.parseHTTPPort()
	if err != nil {
		return Config{}, err
	}
	path := env.valueOrDefault("MCP_HTTP_PATH", "/mcp")
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?# \t\r\n") {
		return Config{}, fmt.Errorf("MCP_HTTP_PATH must be an absolute path without query, fragment, or whitespace")
	}
	prefixes := env.parseTokenPrefixes()

	apiURL := env.valueOrDefault("MONDAY_API_URL", defaultAPIURL)
	parsed, err := url.Parse(apiURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return Config{}, fmt.Errorf("MONDAY_API_URL must be a valid HTTPS URL")
	}
	apiVersion := env.valueOrDefault("MONDAY_API_VERSION", defaultAPIVersion)
	if !apiVersionFormat.MatchString(apiVersion) {
		return Config{}, fmt.Errorf("MONDAY_API_VERSION must use monday's YYYY-MM format")
	}

	timeout, err := env.parseDuration("MCP_HTTP_TIMEOUT", 15*time.Second)
	if err != nil {
		return Config{}, err
	}
	if timeout > 120*time.Second {
		return Config{}, fmt.Errorf("MCP_HTTP_TIMEOUT must be at most 120s")
	}
	maxResponseBytes, err := env.parseInt64("MCP_MAX_RESPONSE_BYTES", 4*1024*1024)
	if err != nil || maxResponseBytes < 1024 || maxResponseBytes > 64*1024*1024 {
		return Config{}, fmt.Errorf("MCP_MAX_RESPONSE_BYTES must be between 1024 bytes and 64 MiB")
	}
	retries, err := env.parseInt64("MCP_MAX_RETRIES", 2)
	if err != nil || retries < 0 || retries > 5 {
		return Config{}, fmt.Errorf("MCP_MAX_RETRIES must be between 0 and 5")
	}
	maxRequestBytes, err := env.parseInt64("MCP_MAX_REQUEST_BYTES", 10*1024*1024)
	if err != nil || maxRequestBytes < 1024 || maxRequestBytes > 128*1024*1024 {
		return Config{}, fmt.Errorf("MCP_MAX_REQUEST_BYTES must be between 1024 bytes and 128 MiB")
	}
	rateLimitRPM, err := env.parseInt64("MCP_HTTP_RATE_LIMIT_RPM", 120)
	if err != nil || rateLimitRPM < 0 || rateLimitRPM > 10000 {
		return Config{}, fmt.Errorf("MCP_HTTP_RATE_LIMIT_RPM must be between 0 and 10000")
	}
	requireTLS, err := env.parseBool("MCP_HTTP_REQUIRE_TLS", false)
	if err != nil {
		return Config{}, err
	}
	validateBearer, err := env.parseBool("MCP_HTTP_VALIDATE_TOKEN", true)
	if err != nil {
		return Config{}, err
	}
	bulkConcurrency, err := env.parseInt64("MCP_BULK_MAX_CONCURRENCY", 4)
	if err != nil || bulkConcurrency < 1 || bulkConcurrency > 10 {
		return Config{}, fmt.Errorf("MCP_BULK_MAX_CONCURRENCY must be between 1 and 10")
	}
	toolProfile, err := env.parseToolProfile()
	if err != nil {
		return Config{}, err
	}

	level, err := env.parseAccessLevel()
	if err != nil {
		return Config{}, err
	}
	serverInstructions := strings.TrimSpace(env.get("MCP_SERVER_INSTRUCTIONS"))
	if len(serverInstructions) > maxServerInstructions {
		return Config{}, fmt.Errorf("MCP_SERVER_INSTRUCTIONS must be at most %d characters", maxServerInstructions)
	}
	writeToolAllowlist, err := env.parseToolList("MCP_WRITE_TOOL_ALLOWLIST")
	if err != nil {
		return Config{}, err
	}
	boards, err := env.parseIDList("MONDAY_WRITE_BOARD_ALLOWLIST")
	if err != nil {
		return Config{}, err
	}
	workspaces, err := env.parseIDList("MONDAY_WRITE_WORKSPACE_ALLOWLIST")
	if err != nil {
		return Config{}, err
	}
	workspaceID := strings.TrimSpace(env.get("MONDAY_WORKSPACE_ID"))
	if workspaceID != "" {
		if _, err := strconv.ParseUint(workspaceID, 10, 64); err != nil {
			return Config{}, fmt.Errorf("MONDAY_WORKSPACE_ID must be a single numeric workspace ID (names are not unique in monday)")
		}
	}
	reportMax, err := env.parseInt64("MCP_REPORT_MAX_ITEMS", 500)
	if err != nil || reportMax < 1 || reportMax > 5000 {
		return Config{}, fmt.Errorf("MCP_REPORT_MAX_ITEMS must be between 1 and 5000")
	}
	logLevel := strings.ToLower(strings.TrimSpace(env.valueOrDefault("MCP_LOG_LEVEL", "info")))
	switch logLevel {
	case "debug", "info", "warn", "error":
	default:
		return Config{}, fmt.Errorf("MCP_LOG_LEVEL must be debug, info, warn, or error")
	}

	auditLog := strings.ToLower(strings.TrimSpace(env.valueOrDefault("MCP_AUDIT_LOG", AuditOff)))
	if auditLog != AuditOff && auditLog != AuditStderr {
		return Config{}, fmt.Errorf("MCP_AUDIT_LOG must be %s or %s", AuditOff, AuditStderr)
	}

	return Config{
		AuditLog:                auditLog,
		APIToken:                token,
		OAuthTokenFile:          oauthTokenFile,
		TokenSource:             tokenSource,
		Transport:               transport,
		HTTPHost:                host,
		HTTPPort:                port,
		HTTPPath:                path,
		AuthMode:                authMode,
		AllowSharedToken:        allowShared,
		ClientKey:               strings.TrimSpace(env.lookup("MCP_CLIENT_KEY")),
		AllowedTokenPrefixes:    prefixes,
		APIVersion:              env.valueOrDefault("MONDAY_API_VERSION", defaultAPIVersion),
		APIURL:                  apiURL,
		LogLevel:                logLevel,
		HTTPTimeout:             timeout,
		MaxResponseBytes:        maxResponseBytes,
		MaxRetries:              int(retries),
		ToolProfile:             toolProfile,
		MaxRequestBytes:         maxRequestBytes,
		HTTPRateLimitRPM:        int(rateLimitRPM),
		RequireTLS:              requireTLS,
		ValidateBearer:          validateBearer,
		BulkMaxConcurrency:      int(bulkConcurrency),
		AccessLevel:             level,
		ReadOnly:                level == AccessRead,
		ServerInstructions:      serverInstructions,
		WriteToolAllowlist:      writeToolAllowlist,
		WriteBoardAllowlist:     boards,
		WriteWorkspaceAllowlist: workspaces,
		WorkspaceID:             workspaceID,
		ReportMaxItems:          int(reportMax),
	}, nil
}

// Access levels accepted by MCP_ACCESS_LEVEL.
const (
	AccessRead  = "read"
	AccessWrite = "write"
	AccessFull  = "full"
)

// Tool profiles accepted by MCP_TOOL_PROFILE. They narrow discovery only;
// MCP_ACCESS_LEVEL and the write allowlists remain the security boundary.
const (
	ToolProfileFull           = "full"
	ToolProfileReadOnly       = "read_only"
	ToolProfileDeveloper      = "developer"
	ToolProfileDevOps         = "devops"
	ToolProfileProjectManager = "project_manager"
)

var apiVersionFormat = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}$`)

const maxServerInstructions = 4000

func (env source) parseToolProfile() (string, error) {
	raw := strings.ToLower(strings.TrimSpace(env.get("MCP_TOOL_PROFILE")))
	switch raw {
	case "", ToolProfileFull:
		return ToolProfileFull, nil
	case ToolProfileReadOnly, ToolProfileDeveloper, ToolProfileDevOps, ToolProfileProjectManager:
		return raw, nil
	default:
		return "", fmt.Errorf("MCP_TOOL_PROFILE must be full, read_only, developer, devops, or project_manager")
	}
}

// parseAccessLevel reads the stable MCP_ACCESS_LEVEL contract.
// MCP_READ_ONLY was removed before v1.0.0; keeping one source of truth avoids
// contradictory policies when both variables are present.
func (env source) parseAccessLevel() (string, error) {
	if strings.TrimSpace(env.get("MCP_READ_ONLY")) != "" {
		return "", fmt.Errorf("MCP_READ_ONLY was removed; use MCP_ACCESS_LEVEL=read, write, or full")
	}
	raw := strings.ToLower(strings.TrimSpace(env.get("MCP_ACCESS_LEVEL")))
	switch raw {
	case "":
		return AccessWrite, nil
	case AccessRead, AccessWrite, AccessFull:
		return raw, nil
	default:
		return "", fmt.Errorf("MCP_ACCESS_LEVEL must be read, write, or full")
	}
}

func (env source) parseToolList(name string) ([]string, error) {
	raw := strings.TrimSpace(env.get(name))
	if raw == "" {
		return nil, nil
	}
	var tools []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		tool := strings.TrimSpace(part)
		if tool == "" {
			continue
		}
		if strings.ContainsAny(tool, " \t\r\n") {
			return nil, fmt.Errorf("%s must be a comma-separated list of tool names", name)
		}
		if !seen[tool] {
			tools = append(tools, tool)
			seen[tool] = true
		}
	}
	return tools, nil
}

func (env source) parseIDList(name string) ([]string, error) {
	raw := strings.TrimSpace(env.get(name))
	if raw == "" {
		return nil, nil
	}
	var ids []string
	for _, part := range strings.Split(raw, ",") {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if _, err := strconv.ParseUint(id, 10, 64); err != nil {
			return nil, fmt.Errorf("%s must be a comma-separated list of numeric IDs", name)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (env source) valueOrDefault(name, fallback string) string {
	value := strings.TrimSpace(env.get(name))
	if value == "" {
		return fallback
	}
	return value
}

func (env source) parseDuration(name string, fallback time.Duration) (time.Duration, error) {
	value := env.valueOrDefault(name, fallback.String())
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", name)
	}
	return parsed, nil
}

func (env source) parseInt64(name string, fallback int64) (int64, error) {
	value := env.valueOrDefault(name, strconv.FormatInt(fallback, 10))
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", name)
	}
	return parsed, nil
}

func (env source) parseHTTPPort() (int, error) {
	value := env.valueOrDefault("MCP_HTTP_PORT", "8080")
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > 65535 {
		return 0, fmt.Errorf("MCP_HTTP_PORT must be between 1 and 65535")
	}
	return parsed, nil
}

func (env source) parseAuthMode(transport string) (string, error) {
	fallback := "env"
	if transport == "streamable-http" {
		fallback = "request"
	}
	mode := strings.ToLower(strings.TrimSpace(env.valueOrDefault("MCP_AUTH_MODE", fallback)))
	if mode != "env" && mode != "request" {
		return "", fmt.Errorf("MCP_AUTH_MODE must be env or request")
	}
	return mode, nil
}

func (env source) parseBool(name string, fallback bool) (bool, error) {
	value := strings.TrimSpace(env.get(name))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false", name)
	}
	return parsed, nil
}

func (env source) parseTokenPrefixes() []string {
	raw := strings.TrimSpace(env.lookup("MCP_ALLOWED_TOKEN_PREFIXES"))
	if raw == "" {
		return nil
	}
	var prefixes []string
	for _, part := range strings.Split(raw, ",") {
		if prefix := strings.TrimSpace(part); prefix != "" {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}
