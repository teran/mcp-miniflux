package application

import (
	"testing"

	"github.com/sirupsen/logrus/hooks/test"

	"github.com/teran/mcp-miniflux/domain/app"
	"github.com/teran/mcp-miniflux/domain/tools"
)

// TestLogToolSurfaceLogsEveryTool locks L10/L05GO: the startup tool-surface log
// emits one info line per registered tool carrying the tool name, a non-empty
// title and always_present:true (all tools are STATIC, L11). It drives the real
// 25-definition surface from allDefs() so the actual tool set is covered.
func TestLogToolSurfaceLogsEveryTool(t *testing.T) {
	l, hook := test.NewNullLogger()

	var tools []app.Tool
	for _, def := range allDefs() {
		tools = append(tools, app.Tool{Def: def, Handler: &fakeHandler{}})
	}

	LogToolSurface(l, tools)

	entries := hook.AllEntries()
	if len(entries) != len(tools) {
		t.Fatalf("expected %d log entries (one per tool), got %d", len(tools), len(entries))
	}
	for i, e := range entries {
		if e.Message != "registered tool" {
			t.Errorf("entry %d message = %q, want %q", i, e.Message, "registered tool")
		}
		if e.Data["tool"] != tools[i].Def.Name() {
			t.Errorf("entry %d tool = %v, want %q", i, e.Data["tool"], tools[i].Def.Name())
		}
		if title, _ := e.Data["title"].(string); title == "" {
			t.Errorf("entry %d title missing/empty for tool %q", i, tools[i].Def.Name())
		}
		if e.Data["always_present"] != true {
			t.Errorf("entry %d always_present = %v, want true (L11)", i, e.Data["always_present"])
		}
	}
}

// TestLogToolSurfaceNilLoggerNoop locks the disabled-logger path (L02): a nil
// logger must not panic and must emit nothing.
func TestLogToolSurfaceNilLoggerNoop(t *testing.T) {
	LogToolSurface(nil, []app.Tool{{Def: &tools.ListFeeds{}, Handler: &fakeHandler{}}})

	// No panic is the assertion; nothing to inspect on a nil logger.
}

// TestLogToolSurfaceEmptyTools locks the empty-surface path: no entries.
func TestLogToolSurfaceEmptyTools(t *testing.T) {
	l, hook := test.NewNullLogger()
	LogToolSurface(l, nil)
	if n := len(hook.AllEntries()); n != 0 {
		t.Errorf("expected no log entries for empty surface, got %d", n)
	}
}
