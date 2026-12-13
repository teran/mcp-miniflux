package tools

import (
	"strings"
	"testing"
)

// expectedGuidanceURIs maps each tool to the guidance URI(s) its Instructions()
// must name (M08/N48). Every tool references the tool-grouping model
// (GuidanceTools); tools whose behaviour touches the security model
// (open-world discovery, secret/credential handling, destructive delete)
// additionally reference GuidanceSecurity.
var expectedGuidanceURIs = map[string][]string{
	// Read
	"list_feeds":             {GuidanceTools},
	"get_feed":               {GuidanceTools},
	"list_categories":        {GuidanceTools},
	"list_entries":           {GuidanceTools},
	"get_entry":              {GuidanceTools},
	"get_feed_entries":       {GuidanceTools},
	"get_counters":           {GuidanceTools},
	"get_me":                 {GuidanceTools},
	"export_opml":            {GuidanceTools},
	"discover_subscriptions": {GuidanceTools, GuidanceSecurity},
	// Write/update
	"create_feed":                {GuidanceTools, GuidanceSecurity},
	"update_feed":                {GuidanceTools, GuidanceSecurity},
	"refresh_feed":               {GuidanceTools},
	"create_category":            {GuidanceTools},
	"update_category":            {GuidanceTools},
	"refresh_category":           {GuidanceTools},
	"mark_feed_entries_read":     {GuidanceTools},
	"mark_category_entries_read": {GuidanceTools},
	"update_entries":             {GuidanceTools},
	"toggle_entry_bookmark":      {GuidanceTools},
	"update_entry":               {GuidanceTools},
	"import_opml":                {GuidanceTools, GuidanceSecurity},
	// Delete
	"delete_feed":     {GuidanceTools, GuidanceSecurity},
	"delete_category": {GuidanceTools, GuidanceSecurity},
	"flush_history":   {GuidanceTools, GuidanceSecurity},
}

// TestInstructionsNameGuidanceURI verifies every tool's Instructions() names the
// relevant self-describing guidance resource URI(s) (M08/N48), so a model-host
// client can navigate from a tool's description to its full contract over the
// protocol. It also fails if a tool is added without an entry in the map.
func TestInstructionsNameGuidanceURI(t *testing.T) {
	for _, h := range allTools() {
		name := h.Name()
		want, ok := expectedGuidanceURIs[name]
		if !ok {
			t.Errorf("tool %q missing from expectedGuidanceURIs — update the map", name)
			continue
		}
		inst := h.Instructions()
		if !strings.Contains(inst, "mcp-miniflux://guidance/") {
			t.Errorf("%s: Instructions() must name a guidance URI (M08/N48); got: %q", name, inst)
		}
		for _, uri := range want {
			if !strings.Contains(inst, uri) {
				t.Errorf("%s: Instructions() must name guidance URI %q (M08/N48); got: %q", name, uri, inst)
			}
		}
	}
}
