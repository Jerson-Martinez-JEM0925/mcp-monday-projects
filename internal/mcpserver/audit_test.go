package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jersonmartinez/mcp-monday-projects/internal/application"
	"github.com/jersonmartinez/mcp-monday-projects/internal/monday"
)

type captureSink struct{ events []AuditEvent }

func (c *captureSink) Record(e AuditEvent) { c.events = append(c.events, e) }

func TestAuditRedactsBodiesTokensAndMalformedIDs(t *testing.T) {
	var out bytes.Buffer
	r := &registry{auditSink: NewJSONAuditSink(&out)}
	secret := "monday_super_secret_token_value_1234567890"
	input := map[string]any{
		"item_id":        "500",
		"board_id":       "Bearer " + secret,
		"api_token_id":   "123",
		"body":           "please use " + secret,
		"content_base64": "c2VjcmV0",
		"dry_run":        true,
		"column_values":  map[string]any{"text": secret},
	}
	ctx := monday.WithRequestToken(WithRequestID(context.Background(), "req-1"), secret)
	r.audit(ctx, "create_update", input, time.Now(), errors.New("boom "+secret))
	line := out.String()
	if strings.Contains(line, secret) || strings.Contains(line, "c2VjcmV0") || strings.Contains(line, "please use") || strings.Contains(line, "boom") {
		t.Fatalf("audit line leaked content: %s", line)
	}
	var event AuditEvent
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		t.Fatal(err)
	}
	if event.RequestID != "req-1" || event.Targets["item_id"] != "500" || event.Targets["board_id"] != redactedValue ||
		event.Targets["api_token_id"] != redactedValue || event.DryRun == nil || !*event.DryRun ||
		event.ErrorCategory != AuditInternal || event.Credential != fingerprint(secret) {
		t.Fatalf("unexpected event: %+v", event)
	}
}

func TestRequestIDIsBounded(t *testing.T) {
	for _, bad := range []string{"", strings.Repeat("a", 65), "line\nbreak", "a b", `{"x":1}`} {
		got := sanitizeRequestID(bad)
		if got == bad || !requestIDRe.MatchString(got) {
			t.Fatalf("sanitizeRequestID(%q) = %q", bad, got)
		}
	}
	if sanitizeRequestID("ok-1.2_3") != "ok-1.2_3" {
		t.Fatal("valid request id was rewritten")
	}
}

func TestErrorCategory(t *testing.T) {
	cases := map[string]error{
		AuditForbidden:  &application.GuardError{Resource: "board", ID: "1"},
		AuditValidation: &application.InputError{Message: "x"},
		AuditNotFound:   &monday.NotFoundError{Resource: "item", ID: "1"},
		AuditInternal:   errors.New("other"),
	}
	for want, err := range cases {
		if got := errorCategory(err); got != want {
			t.Fatalf("errorCategory(%v) = %s, want %s", err, got, want)
		}
	}
	if errorCategory(application.ErrReadOnly) != AuditForbidden || errorCategory(nil) != AuditOK {
		t.Fatal("read-only or nil misclassified")
	}
}

func TestAuditDisabledWithoutSink(t *testing.T) {
	(&registry{}).audit(context.Background(), "x", nil, time.Now(), nil) // must not panic
}
