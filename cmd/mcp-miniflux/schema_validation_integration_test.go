package main_test

// Integration tests for the go-sdk generic AddTool[In,Out] argument-schema
// validation (CONFORM-AUDIT: inputSchema additionalProperties:false + enum
// constraints must be enforced by the SDK BEFORE the handler runs).
//
// These tests drive the REAL composition (registry -> use-case handler ->
// infrastructure resty client -> mock Miniflux) exactly like the other
// integration tests, but focus on the argument-validation boundary. The
// decisive assertion is "NO upstream request is made for invalid input":
//
//   - Under the OLD low-level registration (server.AddTool(ToolHandler)) the
//     go-sdk performs NO input validation, so an extra unknown key or an
//     out-of-enum value flows straight through to the mock upstream — these
//     tests FAIL.
//   - Under the GENERIC registration (mcp.AddTool[In,Out]/ToolHandlerFor) the
//     SDK validates args against each tool's inputSchema before the handler is
//     called, so invalid input is rejected and no upstream request is made —
//     these tests PASS.
//
// The rejection may surface in either SPEC-acceptable form: an IsError
// CallToolResult (the generic SDK path) or a -32602 InvalidParams protocol
// error (the manual handler path). assertRejected accepts both; what matters is
// that the call did not succeed and the upstream saw nothing.

import (
	"net/http"
	"strings"
	"testing"
)

// assertRejected fails unless the call was rejected (either a JSON-RPC protocol
// error or an IsError result) AND no upstream request was made.
func assertRejected(t *testing.T, h *harness, r rpcResponse, status int) {
	t.Helper()
	if status != http.StatusOK && status != http.StatusBadRequest {
		t.Fatalf("unexpected HTTP status %d for rejected call", status)
	}
	if r.Error == nil {
		// Not a protocol error: it must be an IsError tool result.
		res := decodeResult(t, r)
		if !res.IsError {
			t.Fatalf("expected rejected call (protocol error or IsError result), got success: %+v", res)
		}
	}
	if reqs := h.upstream.snapshot(); len(reqs) != 0 {
		t.Errorf("expected NO upstream request for rejected call, got %d: %+v", len(reqs), reqs)
	}
}

// TestIntegrationSchemaRejectsUnknownProperties proves additionalProperties:false
// is enforced by the SDK: an extra key absent from a tool's inputSchema must be
// rejected before any upstream call. The manual handler ignores unknown keys, so
// this ONLY passes once the SDK validates.
func TestIntegrationSchemaRejectsUnknownProperties(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name string
		tool string
		args map[string]any
	}{
		{"list_feeds extra key", "list_feeds", map[string]any{"category_id": 1, "surprise": true}},
		{"get_feed extra key", "get_feed", map[string]any{"feed_id": 1, "bogus": 2}},
		{"list_entries extra key", "list_entries", map[string]any{"bogus": 1}},
		{"create_feed extra key", "create_feed", map[string]any{"feed_url": "https://x/rss", "bogus": 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, status := callTool(t, h.srv.URL, tc.tool, tc.args, "client-token", "")
			assertRejected(t, h, r, status)
		})
	}
}

// TestIntegrationSchemaRejectsOutOfEnum proves the inputSchema enum constraints
// (status/order/direction) are enforced by the SDK: an out-of-enum value must be
// rejected before any upstream call. The manual handler accepts any string for
// these filters, so this ONLY passes once the SDK validates.
func TestIntegrationSchemaRejectsOutOfEnum(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name string
		tool string
		args map[string]any
	}{
		{"list_entries bad status", "list_entries", map[string]any{"status": "garbage"}},
		{"list_entries bad order", "list_entries", map[string]any{"order": "bogus_order"}},
		{"list_entries bad direction", "list_entries", map[string]any{"direction": "sideways"}},
		{"get_feed_entries bad status", "get_feed_entries", map[string]any{"feed_id": 1, "status": "wat"}},
		{"update_entries bad status", "update_entries", map[string]any{"entry_ids": []int{1}, "status": "nope"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, status := callTool(t, h.srv.URL, tc.tool, tc.args, "client-token", "")
			assertRejected(t, h, r, status)
		})
	}
}

// TestIntegrationSchemaEnforcesBoundsAndRequired is regression coverage: the
// size/type/required constraints that the manual handler already enforces must
// keep working through the migrated SDK path. These are rejected both before and
// after the migration.
func TestIntegrationSchemaEnforcesBoundsAndRequired(t *testing.T) {
	h := newHarness(t)

	big := make([]int, 1001)
	for i := range big {
		big[i] = i
	}

	cases := []struct {
		name string
		tool string
		args map[string]any
	}{
		{"list_entries limit over max", "list_entries", map[string]any{"limit": 2000}},
		{"update_entries over 1000 ids", "update_entries", map[string]any{"entry_ids": big}},
		{"import_opml oversized opml", "import_opml", map[string]any{"opml": strings.Repeat("a", 1<<20+1)}},
		{"get_feed missing required feed_id", "get_feed", map[string]any{}},
		{"discover_subscriptions missing required url", "discover_subscriptions", map[string]any{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, status := callTool(t, h.srv.URL, tc.tool, tc.args, "client-token", "")
			assertRejected(t, h, r, status)
		})
	}
}

// TestIntegrationSchemaAllowsValidListEntries proves the migration did not break
// the happy path: a fully-populated valid list_entries call (every enum value in
// range plus filters) succeeds end-to-end and reaches the mock upstream exactly
// once.
func TestIntegrationSchemaAllowsValidListEntries(t *testing.T) {
	h := newHarness(t)

	r, status := callTool(t, h.srv.URL, "list_entries", map[string]any{
		"status":      "unread",
		"order":       "published_at",
		"direction":   "desc",
		"limit":       100,
		"starred":     false,
		"category_id": 3,
		"search":      "golang",
	}, "client-token", "")
	if status != http.StatusOK {
		t.Fatalf("list_entries status = %d, want 200", status)
	}
	if r.Error != nil {
		t.Fatalf("list_entries protocol error: %+v", r.Error)
	}
	res := decodeResult(t, r)
	if res.IsError {
		t.Fatalf("list_entries tool error; content=%+v", res.Content)
	}

	reqs := h.upstream.snapshot()
	if len(reqs) != 1 {
		t.Fatalf("expected 1 upstream request for valid list_entries, got %d: %+v", len(reqs), reqs)
	}
	if reqs[0].Method != http.MethodGet || reqs[0].Path != "/v1/entries" {
		t.Errorf("upstream call = %s %s, want GET /v1/entries", reqs[0].Method, reqs[0].Path)
	}
}
