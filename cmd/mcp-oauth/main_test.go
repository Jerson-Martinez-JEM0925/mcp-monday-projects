package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func env(file string) func(string) string {
	values := map[string]string{"MCP_OAUTH_CLIENT_ID": "c", "MCP_OAUTH_CLIENT_SECRET": "s", "MCP_OAUTH_TOKEN_FILE": file}
	return func(k string) string { return values[k] }
}

func TestRunUsageAndErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), nil, env("x"), strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatalf("no args: %d", code)
	}
	if code := run(context.Background(), []string{"help"}, env("x"), nil, &out, &errOut); code != 0 || !strings.Contains(out.String(), "--manual") {
		t.Fatalf("help: %d %s", code, out.String())
	}
	if code := run(context.Background(), []string{"nope"}, env("x"), nil, &out, &errOut); code != 2 {
		t.Fatalf("unknown command: %d", code)
	}
	if code := run(context.Background(), []string{"login", "--bogus"}, env("x"), nil, &out, &errOut); code != 2 {
		t.Fatalf("unknown flag: %d", code)
	}
	if code := run(context.Background(), []string{"status"}, func(string) string { return "" }, nil, &out, &errOut); code != 2 {
		t.Fatalf("missing config: %d", code)
	}
}

func TestRunStatusJSONWithoutToken(t *testing.T) {
	var out, errOut bytes.Buffer
	file := filepath.Join(t.TempDir(), "oauth.json")
	code := run(context.Background(), []string{"status", "--json"}, env(file), nil, &out, &errOut)
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	var st map[string]any
	if err := json.Unmarshal(out.Bytes(), &st); err != nil || st["authorized"] != false {
		t.Fatalf("json %s err %v", out.String(), err)
	}
}
