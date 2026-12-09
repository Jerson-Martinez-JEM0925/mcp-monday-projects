package mcpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jersonmartinez/mcp-monday-projects/internal/application"
	"github.com/jersonmartinez/mcp-monday-projects/internal/domain"
	"github.com/jersonmartinez/mcp-monday-projects/internal/monday"
)

// Audit error categories. They are coarse on purpose: error text is never
// recorded because it may echo user content.
const (
	AuditOK         = "ok"
	AuditForbidden  = "forbidden"
	AuditValidation = "validation"
	AuditNotFound   = "not_found"
	AuditRateLimit  = "rate_limit"
	AuditInternal   = "internal"
)

const (
	maxRequestIDLen   = 64
	maxAuditTargets   = 16
	redactedValue     = "[redacted]"
	auditTargetMaxLen = 40
)

var (
	requestIDRe   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	auditTargetRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	sensitiveKey  = regexp.MustCompile(`(?i)token|secret|key|password|authorization|credential`)
)

// AuditEvent is one JSON line written by the audit sink. It never carries
// argument bodies, file contents, tokens, or error messages.
type AuditEvent struct {
	Time          string            `json:"time"`
	RequestID     string            `json:"request_id"`
	Tool          string            `json:"tool"`
	Outcome       string            `json:"outcome"`
	ErrorCategory string            `json:"error_category,omitempty"`
	DurationMS    int64             `json:"duration_ms"`
	Credential    string            `json:"credential,omitempty"`
	DryRun        *bool             `json:"dry_run,omitempty"`
	Targets       map[string]string `json:"targets,omitempty"`
}

// AuditSink receives one event per mutating tool call.
type AuditSink interface{ Record(AuditEvent) }

type jsonAuditSink struct {
	mu sync.Mutex
	w  io.Writer
}

// NewJSONAuditSink writes one JSON object per line to w. Write failures are
// dropped: auditing must never change the outcome of a tool call.
func NewJSONAuditSink(w io.Writer) AuditSink { return &jsonAuditSink{w: w} }

func (s *jsonAuditSink) Record(event AuditEvent) {
	line, err := json.Marshal(event)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.w.Write(append(line, '\n'))
}

type requestIDKey struct{}

// WithRequestID attaches a request identifier to ctx. Values that are not
// short, plain identifiers are replaced by a generated one, so a caller cannot
// inject log content or oversized strings.
func WithRequestID(ctx context.Context, candidate string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, sanitizeRequestID(candidate))
}

func sanitizeRequestID(candidate string) string {
	if len(candidate) <= maxRequestIDLen && requestIDRe.MatchString(candidate) {
		return candidate
	}
	return newRequestID()
}

func newRequestID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(buf)
}

func requestIDFrom(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok && id != "" {
		return id
	}
	return newRequestID()
}

// errorCategory classifies an error without retaining its text.
func errorCategory(err error) string {
	if err == nil {
		return AuditOK
	}
	var guardErr *application.GuardError
	var scopeErr *application.ScopeError
	var inputErr *application.InputError
	var validationErr *domain.ValidationError
	var notFound *monday.NotFoundError
	switch {
	case errors.Is(err, application.ErrReadOnly), errors.As(err, &guardErr), errors.As(err, &scopeErr):
		return AuditForbidden
	case errors.As(err, &inputErr), errors.As(err, &validationErr):
		return AuditValidation
	case errors.As(err, &notFound):
		return AuditNotFound
	case rateLimitFailure(err):
		return AuditRateLimit
	}
	return AuditInternal
}

// auditTargets extracts identifier-like arguments (keys "id" or ending in
// "_id") and the dry_run flag. Every other argument, such as bodies, names,
// values, and file contents, is ignored. A value that is not a short plain
// identifier, or whose key looks sensitive, is replaced by "[redacted]".
func auditTargets(input any) (map[string]string, *bool) {
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, nil
	}
	var args map[string]any
	if json.Unmarshal(raw, &args) != nil {
		return nil, nil
	}
	names := make([]string, 0, len(args))
	for name := range args {
		names = append(names, name)
	}
	sort.Strings(names)
	var dryRun *bool
	targets := map[string]string{}
	for _, name := range names {
		value := args[name]
		if flag, ok := value.(bool); ok && name == "dry_run" {
			dryRun = &flag
			continue
		}
		if name != "id" && !strings.HasSuffix(name, "_id") {
			continue
		}
		if len(targets) >= maxAuditTargets {
			break
		}
		text, ok := value.(string)
		if !ok {
			if number, isNumber := value.(float64); isNumber {
				text, ok = strconv.FormatFloat(number, 'f', -1, 64), true
			}
		}
		if !ok || text == "" {
			continue
		}
		if sensitiveKey.MatchString(name) || !auditTargetRe.MatchString(text) {
			text = redactedValue
		}
		targets[name] = text
	}
	if len(targets) == 0 {
		targets = nil
	}
	return targets, dryRun
}

func (r *registry) audit(ctx context.Context, tool string, input any, started time.Time, err error) {
	if r.auditSink == nil {
		return
	}
	targets, dryRun := auditTargets(input)
	event := AuditEvent{
		Time: started.UTC().Format(time.RFC3339Nano), RequestID: requestIDFrom(ctx), Tool: tool,
		Outcome: AuditOK, DurationMS: time.Since(started).Milliseconds(), DryRun: dryRun, Targets: targets,
	}
	if err != nil {
		event.Outcome = "error"
		event.ErrorCategory = errorCategory(err)
	}
	if token, ok := monday.RequestTokenFromContext(ctx); ok {
		event.Credential = fingerprint(token)
	}
	r.auditSink.Record(event)
}
