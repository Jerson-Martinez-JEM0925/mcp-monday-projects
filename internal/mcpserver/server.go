package mcpserver

import (
	"context"
	"os"
	"runtime"

	"github.com/jersonmartinez/mcp-monday-projects/internal/application"
	"github.com/jersonmartinez/mcp-monday-projects/internal/config"
	"github.com/jersonmartinez/mcp-monday-projects/internal/domain"
	"github.com/jersonmartinez/mcp-monday-projects/internal/monday"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Version is the server release version.
const Version = "1.9.0"

// ServerInfoInput is intentionally empty; it makes the diagnostic tool easy to call.
type ServerInfoInput struct{}

// ServerInfoOutput describes the running MCP binary without exposing secrets.
type ServerInfoOutput struct {
	Name         string         `json:"name"`
	Version      string         `json:"version"`
	Runtime      string         `json:"runtime"`
	APIVersion   string         `json:"api_version"`
	AccessLevel  string         `json:"access_level"`
	Profile      string         `json:"profile,omitempty"`
	ToolProfile  string         `json:"tool_profile"`
	ToolCount    int            `json:"tool_count"`
	HiddenTools  int            `json:"hidden_write_tools"`
	WritePolicy  map[string]any `json:"write_policy"`
	ReportBudget int            `json:"report_max_items"`
	// WorkspaceScope is set when MONDAY_WORKSPACE_ID confines the server.
	WorkspaceScope *WorkspaceScope `json:"workspace_scope,omitempty"`
}

// WorkspaceScope describes the workspace the server is confined to.
type WorkspaceScope struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	Error string `json:"error,omitempty"`
}

// ServerInfo returns safe build/runtime metadata. It is kept as a standalone
// handler for backwards compatibility.
func ServerInfo(_ context.Context, _ *mcp.CallToolRequest, _ ServerInfoInput) (*mcp.CallToolResult, ServerInfoOutput, error) {
	return nil, ServerInfoOutput{Name: "mcp-monday-projects", Version: Version, Runtime: runtime.Version(), APIVersion: "configured-at-runtime"}, nil
}

// Options configure a server built around an existing application service.
type Options struct {
	APIVersion string
	// Profile is the active MCP_PROFILE name, reported by server_info.
	Profile string
	// AccessLevel is read, write, or full; empty derives it from ReadOnly.
	AccessLevel string
	ReadOnly    bool
	// ServerInstructions replaces the built-in instructions when non-empty.
	ServerInstructions string
	// WriteToolAllowlist restricts registered non-read tools by exact name.
	WriteToolAllowlist []string
	ReportMaxItems     int
	// ToolProfile narrows the discovery surface for an operator role.
	ToolProfile string
	// TokenSource and OAuthTokenFile describe the credential for oauth_status.
	TokenSource    string
	OAuthTokenFile string
	// AuditSink receives one redacted event per mutating tool call. Nil disables auditing.
	AuditSink AuditSink
}

// level resolves the effective access level.
func (o Options) level() string {
	switch {
	case o.AccessLevel != "":
		return o.AccessLevel
	case o.ReadOnly:
		return config.AccessRead
	}
	return config.AccessWrite
}

const baseInstructions = `This server is the source of truth for the configured monday.com workspace and boards.
ALWAYS call tools for items, boards, groups, statuses, owners, and updates; never answer from memory or invent data.
When a list may be partial, follow cursor/has_more fields and say when results are truncated.
Cite item IDs and URLs returned by tools when they are relevant.
Prefer read tools first. Before any write, describe the change and only perform it when the user asked.
If a tool is missing or fails, say so instead of guessing.`

// accessNotes explains the effective access level to the client.
var accessNotes = map[string]string{
	config.AccessRead:  " Access level: read (MCP_ACCESS_LEVEL=read): only read tools are available.",
	config.AccessWrite: " Access level: write (MCP_ACCESS_LEVEL=write): create, update, and archive are available; permanent deletes are not.",
	config.AccessFull: " Access level: full (MCP_ACCESS_LEVEL=full): delete_* tools PERMANENTLY delete and require confirm=true; " +
		"prefer archive_* unless the user explicitly asks for a permanent delete.",
}

// instructions tells the client the access level and how to pick a workspace.
func instructions(level, scope, custom string) string {
	if custom != "" {
		return custom
	}
	return baseInstructions + accessNotes[level] + workspaceNote(scope)
}

func workspaceNote(scope string) string {
	if scope != "" {
		return " This server is scoped to workspace " + scope +
			" (MONDAY_WORKSPACE_ID): omit workspace_id to use it; every other workspace, and any board or item outside it, is refused. " +
			"Call server_info to see the workspace name."
	}
	return " No workspace scope is configured: resolve the workspace from the user's request, " +
		"or call list_workspaces and ask the user which workspace to act on before any write."
}

// New creates the MCP server from configuration and registers every tool.
func New(cfg config.Config) (*mcp.Server, error) {
	client := monday.NewClient(cfg)
	guard := application.NewWriteGuard(cfg.ReadOnly, cfg.WriteBoardAllowlist, cfg.WriteWorkspaceAllowlist)
	svc := application.NewService(client, application.Options{
		Guard: guard, ReportMaxItems: cfg.ReportMaxItems, WorkspaceScope: cfg.WorkspaceID,
		AllowDelete: cfg.AccessLevel == config.AccessFull, BulkMaxConcurrency: cfg.BulkMaxConcurrency,
	})
	server, _, err := NewWithService(svc, Options{
		APIVersion: cfg.APIVersion, Profile: cfg.Profile, AccessLevel: cfg.AccessLevel, ReadOnly: cfg.ReadOnly,
		ServerInstructions: cfg.ServerInstructions, WriteToolAllowlist: cfg.WriteToolAllowlist, ReportMaxItems: cfg.ReportMaxItems, ToolProfile: cfg.ToolProfile,
		TokenSource: cfg.TokenSource, OAuthTokenFile: cfg.OAuthTokenFile, AuditSink: auditSinkFor(cfg.AuditLog),
	})
	return server, err
}

// NewWithService builds the server around a service and returns its catalog.
func NewWithService(svc *application.Service, options Options) (*mcp.Server, []ToolSpec, error) {
	server := mcp.NewServer(&mcp.Implementation{Name: "mcp-monday-projects", Title: "monday.com MCP", Version: Version}, &mcp.ServerOptions{
		Instructions: instructions(options.level(), svc.WorkspaceScope(), options.ServerInstructions),
	})
	level := options.level()
	allowlist := make(map[string]bool, len(options.WriteToolAllowlist))
	for _, name := range options.WriteToolAllowlist {
		allowlist[name] = true
	}
	toolProfile := options.ToolProfile
	if toolProfile == "" {
		toolProfile = config.ToolProfileFull
	}
	r := &registry{server: server, svc: svc, readOnly: level == config.AccessRead, full: level == config.AccessFull, writeToolAllowlist: allowlist, toolProfile: toolProfile, metrics: newToolMetrics(), auditSink: options.AuditSink}

	add(r, ToolSpec{Name: "server_info", Category: CatDiagnostics, Title: "Server info", ReadOnly: true,
		Description: "Return safe server metadata: version, runtime, API version, tool count, the active profile (MCP_PROFILE), the access level (MCP_ACCESS_LEVEL), the effective write policy (allowlists), and the workspace scope (MONDAY_WORKSPACE_ID) with its resolved name."},
		func(ctx context.Context, _ ServerInfoInput) (ServerInfoOutput, error) {
			out := ServerInfoOutput{
				Name: "mcp-monday-projects", Version: Version, Runtime: runtime.Version(), APIVersion: options.APIVersion, AccessLevel: level, Profile: options.Profile,
				ToolProfile: toolProfile, ToolCount: len(r.specs), HiddenTools: len(r.skipped), WritePolicy: svc.Guard().Describe(), ReportBudget: options.ReportMaxItems,
			}
			if scope := svc.WorkspaceScope(); scope != "" {
				out.WorkspaceScope = &WorkspaceScope{ID: scope}
				if workspace, err := svc.GetWorkspace(ctx, scope); err != nil {
					out.WorkspaceScope.Error = err.Error()
				} else {
					out.WorkspaceScope.Name = workspace.Name
				}
			}
			return out, nil
		})
	add(r, ToolSpec{Name: "list_tool_catalog", Category: CatDiagnostics, Title: "Tool catalog", ReadOnly: true,
		Description: "List every registered tool with its category, read-only/destructive hints, and required capability. Optionally filter by category."},
		func(_ context.Context, in CatalogInput) (CatalogOutput, error) {
			var tools []ToolSpec
			for _, spec := range r.Catalog() {
				if in.Category == "" || spec.Category == in.Category {
					tools = append(tools, spec)
				}
			}
			return CatalogOutput{Tools: tools, Count: len(tools), Categories: CategoryOrder}, nil
		})
	add(r, ToolSpec{Name: "search_tools", Category: CatDiagnostics, Title: "Search tools", ReadOnly: true,
		Description: "Search the registered catalog by keyword and return compact capability metadata without large input/output schemas."},
		func(_ context.Context, in ToolSearchInput) (ToolSearchOutput, error) {
			return searchToolSpecs(r.Catalog(), in.Query, in.Limit), nil
		})
	add(r, ToolSpec{Name: "get_operational_metrics", Category: CatDiagnostics, Title: "Operational metrics", ReadOnly: true,
		Description: "Return privacy-safe aggregate tool latency, error, and rate-limit counters. Arguments, content, tokens, and error messages are never stored."},
		func(_ context.Context, in OperationalMetricsInput) (OperationalMetricsOutput, error) {
			return r.metrics.snapshot(in.Tool), nil
		})
	add(r, ToolSpec{Name: "get_me", Category: CatDiagnostics, Title: "Authenticated user", ReadOnly: true,
		Description: "Return the user and account behind the configured token (connectivity check). Never returns the token."},
		func(ctx context.Context, _ struct{}) (MeOutput, error) {
			me, err := svc.Me(ctx)
			if err != nil {
				return MeOutput{}, wrap("get me", err)
			}
			return MeOutput{Me: *me}, nil
		})
	addAuthStatusTool(r, options)
	add(r, ToolSpec{Name: "get_api_status", Category: CatDiagnostics, Title: "API budget and version", ReadOnly: true,
		Description: "Return monday's remaining per-minute complexity budget, reset time, and the API version that served the request."},
		func(ctx context.Context, _ struct{}) (APIStatusOutput, error) {
			complexity, version, err := svc.APIStatus(ctx)
			if err != nil {
				return APIStatusOutput{}, wrap("get api status", err)
			}
			used := 0.0
			if complexity.Before > 0 {
				used = float64(complexity.Before-complexity.After) * 100 / float64(complexity.Before)
			}
			return APIStatusOutput{Complexity: complexity, Version: version, BudgetUsedPct: used}, nil
		})

	registerStructureTools(r)
	registerItemTools(r)
	registerCollaborationTools(r)
	registerReportTools(r)
	registerProgramTools(r)
	registerQualityTools(r)
	registerAutomationTools(r)
	registerWorkflowTools(r)
	registerDeleteTools(r)
	registerPrompts(server)
	if err := r.validateWriteToolAllowlist(); err != nil {
		return nil, nil, err
	}
	return server, r.Catalog(), nil
}

// CatalogInput filters the tool catalog.
type CatalogInput struct {
	Category string `json:"category,omitempty" jsonschema:"optional category filter, e.g. items.write or reports"`
}

// CatalogOutput lists tool metadata.
type CatalogOutput struct {
	Tools      []ToolSpec `json:"tools"`
	Count      int        `json:"count"`
	Categories []string   `json:"categories"`
}

// MeOutput wraps the authenticated identity.
type MeOutput struct {
	Me domain.Me `json:"me"`
}

// APIStatusOutput reports the complexity budget.
type APIStatusOutput struct {
	Complexity    domain.Complexity `json:"complexity"`
	Version       domain.APIVersion `json:"version"`
	BudgetUsedPct float64           `json:"budget_used_pct"`
}

// auditSinkFor maps MCP_AUDIT_LOG to a sink. Audit lines go to stderr so they
// never mix with the stdio protocol stream.
func auditSinkFor(mode string) AuditSink {
	if mode == config.AuditStderr {
		return NewJSONAuditSink(os.Stderr)
	}
	return nil
}
