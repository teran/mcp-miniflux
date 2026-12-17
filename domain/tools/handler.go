// Package tools declares the MCP tool surface (SPEC §4, §6.2; S02/S03/S08/S09/
// S12). Each tool is a struct implementing the Handler interface; the zero value
// exposes all definition methods (Name/InputSchema/OutputSchema/Annotations/
// Instructions) without any injected dependency. Execution lives in the
// application layer (application/handlers); this package is definition-only.
package tools

import (
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Handler is the common interface every tool implements (SPEC §6.2). It exposes
// only the definition surface (name, schemas, annotations, instructions);
// execution is wired in the application layer via the dmf.Client port.
type Handler interface {
	Name() string
	InputSchema() *map[string]any
	OutputSchema() *map[string]any
	Annotations() mcp.ToolAnnotations
	Instructions() string
}

// Entry-limit bounds exposed in the entry-related tool schemas
// (mnd-friendly named constants).
const (
	entryLimitDefault = 100
	entryLimitMax     = 1000

	// OPMLMaxLen caps the import_opml `opml` argument at 1 MiB (SPEC
	// §7-S14(c) V1): large enough for any realistic OPML subscription export,
	// small enough to bound the payload forwarded to Miniflux against
	// XML-bomb/resource exhaustion. Single source of truth shared by the input
	// schema (maxLength) and the application-layer handler.
	OPMLMaxLen = 1048576
)

// ptrBool returns a pointer to a copy of b. The intermediate copy keeps the
// helper out of the "new(expr)" inlining pattern while preserving semantics.
func ptrBool(b bool) *bool {
	p := b

	return &p
}

// objectSchema builds a strict JSON object input schema with
// additionalProperties:false (S08).
func objectSchema(properties map[string]any, required []string) *map[string]any {
	s := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
	}
	if len(properties) > 0 {
		s["properties"] = properties
	}
	if len(required) > 0 {
		s["required"] = required
	}

	return &s
}

// integerProp returns a JSON schema for an integer property.
func integerProp() map[string]any { return map[string]any{"type": "integer"} }

// stringProp returns a JSON schema for a string property.
func stringProp() map[string]any { return map[string]any{"type": "string"} }

// stringPropMax returns a JSON schema for a string property capped at maxLen
// characters via JSON Schema maxLength (used for the import_opml `opml`
// argument, SPEC §7-S14(c) V1).
func stringPropMax(maxLen int) map[string]any {
	return map[string]any{"type": "string", "maxLength": maxLen}
}

// datetimeProp returns a JSON schema for an RFC3339 date-time string property,
// matching how time.Time marshals (M07/S09).
func datetimeProp() map[string]any {
	return map[string]any{"type": "string", "format": "date-time"}
}

// booleanProp returns a JSON schema for a boolean property.
func booleanProp() map[string]any { return map[string]any{"type": "boolean"} }

// stringEnumProp returns a JSON schema for a string property constrained to
// the given enum values.
func stringEnumProp(values ...string) map[string]any {
	enum := make([]any, 0, len(values))
	for _, v := range values {
		enum = append(enum, v)
	}

	return map[string]any{"type": "string", "enum": enum}
}

// integerArrayProp returns a JSON schema for an integer array property, capped
// at maxLen items.
func integerArrayProp(maxLen int) map[string]any {
	return map[string]any{
		"type":     "array",
		"items":    map[string]any{"type": "integer"},
		"maxItems": maxLen,
	}
}

// arrayProp returns a JSON schema for an array whose items match the given
// object item schema.
func arrayProp(items map[string]any) map[string]any {
	return map[string]any{"type": "array", "items": items}
}

// categoryRefProps returns the properties of the CategoryRef object embedded in
// a Feed.
func categoryRefProps() map[string]any {
	return map[string]any{
		"id":    integerProp(),
		"title": stringProp(),
	}
}

// feedProps returns the properties of a Feed object (M07/S09). Username and
// Password are redacted (S02) but still present as empty strings in the emitted
// JSON (no omitempty), so the schema must declare them as strings.
// checked_at / next_check_at carry the feed freshness signal and marshal as
// RFC3339 date-time strings.
func feedProps() map[string]any {
	return map[string]any{
		"id":            integerProp(),
		"user_id":       integerProp(),
		"feed_url":      stringProp(),
		"site_url":      stringProp(),
		"title":         stringProp(),
		"category":      *objectSchema(categoryRefProps(), nil),
		"status":        stringProp(),
		"error_count":   integerProp(),
		"username":      stringProp(),
		"password":      stringProp(),
		"checked_at":    datetimeProp(),
		"next_check_at": datetimeProp(),
	}
}

// categoryProps returns the properties of a Category object.
func categoryProps() map[string]any {
	return map[string]any{
		"id":          integerProp(),
		"title":       stringProp(),
		"feed_count":  integerProp(),
		"entry_count": integerProp(),
	}
}

// entryProps returns the properties of an Entry object. Time fields are
// marshalled as RFC3339 strings. Miniflux nests the full feed object inside
// every entry (carrying the feed freshness signal), so the strict schema must
// declare it (additionalProperties:false) or the emitted `feed` key would be
// rejected.
func entryProps() map[string]any {
	return map[string]any{
		"id":           integerProp(),
		"user_id":      integerProp(),
		"feed_id":      integerProp(),
		"status":       stringProp(),
		"starred":      booleanProp(),
		"title":        stringProp(),
		"url":          stringProp(),
		"comments_url": stringProp(),
		"published_at": datetimeProp(),
		"created_at":   datetimeProp(),
		"content":      stringProp(),
		"feed":         *objectSchema(feedProps(), nil),
	}
}

// countersProps returns the properties of a Counters object. `feeds` is a
// map[string]CounterTotals keyed by feed id (each value an object of
// {read,unread}), declared as a permissive object.
func countersProps() map[string]any {
	return map[string]any{
		"feeds":  map[string]any{"type": "object"},
		"totals": *objectSchema(map[string]any{"unread": integerProp(), "read": integerProp()}, nil),
	}
}

// meProps returns the properties of a Me object.
func meProps() map[string]any {
	return map[string]any{
		"id":       integerProp(),
		"username": stringProp(),
		"is_admin": booleanProp(),
		"theme":    stringProp(),
	}
}

// feedEntriesProps returns the properties of a FeedEntries (paginated entries)
// object.
func feedEntriesProps() map[string]any {
	return map[string]any{
		"total":   integerProp(),
		"entries": arrayProp(*objectSchema(entryProps(), nil)),
	}
}

// okProps returns the properties of a {"ok": bool} acknowledgement object.
func okProps() map[string]any {
	return map[string]any{"ok": booleanProp()}
}

// opmlProps returns the properties of an {"opml": string} object.
func opmlProps() map[string]any {
	return map[string]any{"opml": stringProp()}
}

// listSchema returns a strict output schema wrapping items of the given object
// item schema under the given list key.
func listSchema(key string, items map[string]any) *map[string]any {
	return objectSchema(map[string]any{key: arrayProp(items)}, nil)
}

// feedSchema returns a strict output schema for a Feed object.
func feedSchema() *map[string]any { return objectSchema(feedProps(), nil) }

// categorySchema returns a strict output schema for a Category object.
func categorySchema() *map[string]any { return objectSchema(categoryProps(), nil) }

// entrySchema returns a strict output schema for an Entry object.
func entrySchema() *map[string]any { return objectSchema(entryProps(), nil) }

// feedEntriesSchema returns a strict output schema for a FeedEntries object.
func feedEntriesSchema() *map[string]any { return objectSchema(feedEntriesProps(), nil) }

// okSchema returns a strict output schema for a {"ok": bool} object.
func okSchema() *map[string]any { return objectSchema(okProps(), nil) }

// withGuidance appends the relevant self-describing guidance resource URI(s) to
// a tool's instruction text (M08/N48). Naming the URI(s) lets a model-host
// client navigate from a tool's description to its full contract over the
// protocol. Every tool references the tool-grouping model (guidance.Tools);
// tools whose behaviour touches the security model (open-world discovery,
// secret/credential handling, destructive delete) additionally reference
// guidance.Security.
func withGuidance(text string, uris ...string) string {
	return text + " See " + strings.Join(uris, ", ") + " for details."
}
