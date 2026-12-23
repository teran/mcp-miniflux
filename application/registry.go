package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/teran/mcp-miniflux/domain/app"
	dmf "github.com/teran/mcp-miniflux/domain/miniflux"
	"github.com/teran/mcp-miniflux/domain/requestid"
)

// fallbackSource is the access-log source identifier used when the inbound
// request carries no X-Real-IP / X-Forwarded-For header (L08). It matches the
// legacy default so tool calls without client-IP headers still log a stable
// source.
const fallbackSource = "mcp"

// RegisterTools declares and registers all tools in deps.Tools on the go-sdk
// server in the order they are supplied (read → write/update → delete, S03;
// SPEC §6.2). The composition root supplies the ordered list (built from the
// use-case handlers) together with the Miniflux port and logger.
func RegisterTools(server *mcp.Server, deps Deps) {
	for _, rt := range deps.Tools {
		registerTool(server, rt, deps.Logger)
	}
}

// registerTool builds an *mcp.Tool from the definition and registers it via the
// SDK's generic AddTool[In, Out] path (S08). The generic path makes the go-sdk
// validate the incoming arguments against the tool's inputSchema
// (additionalProperties:false + enum constraints) and validate the emitted
// output against outputSchema BEFORE the use-case handler runs, closing the S08
// conformance gap. The generic handler delegates to the low-level
// toolCallHandler, which keeps the manual argument validation (asInt/stringArg/
// boolArg/timeArg/requireConfirm and the size caps) as defense-in-depth.
func registerTool(server *mcp.Server, rt app.Tool, logger app.ToolLogger) {
	mcp.AddTool[map[string]any, any](
		server,
		buildTool(rt.Def),
		genericToolCallHandler(rt.Def.Name(), rt.Handler, logger),
	)
}

// genericToolCallHandler adapts the low-level cross-cutting toolCallHandler to
// the SDK's generic ToolHandlerFor[In, Out] shape used by AddTool (S08). The
// SDK runs input validation against inputSchema before invoking this handler,
// so unknown extra keys and out-of-enum values are rejected with an IsError
// CallToolResult and never reach the use-case handler (no upstream call). On
// success it hands the already-redacted StructuredContent back as the typed
// output so the SDK validates it against outputSchema (and repopulates
// StructuredContent), while the handler-built, ANSI-sanitized Content (S09) and
// the redaction (S02) are preserved. Error results (protocol or tool errors)
// return a nil output so the SDK skips output validation.
func genericToolCallHandler(name string, h app.Handler, logger app.ToolLogger) mcp.ToolHandlerFor[map[string]any, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, any, error) {
		res, err := toolCallHandler(name, h, logger)(ctx, req)
		if err != nil || res == nil || res.IsError {
			return res, nil, err
		}

		return res, res.StructuredContent, nil
	}
}

// buildTool maps a tool definition onto the go-sdk *mcp.Tool (name, schemas,
// annotations, description from the instructions).
func buildTool(def app.Definition) *mcp.Tool {
	ann := def.Annotations()

	return &mcp.Tool{
		Name:         def.Name(),
		Description:  def.Instructions(),
		Title:        ann.Title,
		Annotations:  &ann,
		InputSchema:  def.InputSchema(),
		OutputSchema: def.OutputSchema(),
	}
}

// toolCallHandler wraps a use-case handler with the per-call cross-cutting
// concerns: token pass-through, argument parsing, access logging (L08) and
// duration/outcome bookkeeping.
func toolCallHandler(name string, h app.Handler, logger app.ToolLogger) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		start := time.Now()

		// SPEC §3.1 pass-through: thread the inbound X-Auth-Token into ctx so
		// the client's ResolveToken honours it.
		if tok := inboundToken(req); tok != "" {
			ctx = dmf.WithToken(ctx, tok)
		}

		// L09: guarantee a request_id on the access log even when the transport
		// carried none (e.g. stdio mode); preserve an existing one.
		if requestid.FromContext(ctx) == "" {
			ctx = requestid.WithRequestID(ctx, newRequestID())
		}

		args, err := parseArgs(req)
		if err != nil {
			return nil, err
		}
		redacted := dmf.RedactMap(args)

		res, callErr := h.Call(ctx, args)
		outcome := "ok"
		if callErr != nil || (res != nil && res.IsError) {
			outcome = "error"
		}
		if logger != nil {
			logger(ctx, name, redacted, resolveSource(requestHeaders(req)), time.Since(start), outcome)
		}
		if callErr != nil {
			return nil, callErr
		}

		return res, nil
	}
}

// requestHeaders returns the inbound HTTP headers carried by a call request, or
// an empty header set when none are present.
func requestHeaders(req *mcp.CallToolRequest) http.Header {
	if req == nil || req.Extra == nil || req.Extra.Header == nil {
		return http.Header{}
	}

	return req.Extra.Header
}

// headerValue returns the first value of the header field name, matched
// case-insensitively. http.Header.Get canonicalizes both the stored and lookup
// keys, so a non-canonical stored key (e.g. the literal "X-Real-IP") would be
// missed; iterating with EqualFold is robust to any casing.
func headerValue(hdr http.Header, name string) string {
	for k, vv := range hdr {
		if strings.EqualFold(k, name) && len(vv) > 0 {
			return vv[0]
		}
	}

	return ""
}

// requestIDBytes is the number of random bytes in a generated request id (16
// bytes = 32 hex chars, L09).
const requestIDBytes = 16

// resolveSource resolves the access-log `source` from the inbound request
// headers (L08): X-Real-IP takes precedence, then X-Forwarded-For (leftmost
// entry), else the fallback default.
func resolveSource(hdr http.Header) string {
	if realIP := strings.TrimSpace(headerValue(hdr, "X-Real-IP")); realIP != "" {
		return realIP
	}
	if fwd := strings.TrimSpace(headerValue(hdr, "X-Forwarded-For")); fwd != "" {
		if i := strings.IndexByte(fwd, ','); i >= 0 {
			fwd = fwd[:i]
		}
		if ip := strings.TrimSpace(fwd); ip != "" {
			return ip
		}
	}

	return fallbackSource
}

// newRequestID generates a 32-character hex request id (16 random bytes, L09),
// matching the format used by the HTTP request_id middleware.
func newRequestID() string {
	b := make([]byte, requestIDBytes)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failure is effectively unrecoverable; fall back to a
		// time-based id so logging never breaks the request path.
		return hex.EncodeToString([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))
	}

	return hex.EncodeToString(b)
}

// inboundToken extracts the inbound X-Auth-Token from the request headers
// (pass-through, SPEC §3.1). Returns "" when the request carries none (e.g. in
// stdio mode or tests without headers).
func inboundToken(req *mcp.CallToolRequest) string {
	if req == nil || req.Extra == nil || req.Extra.Header == nil {
		return ""
	}

	return req.Extra.Header.Get("X-Auth-Token")
}

// parseArgs unmarshals the raw tool arguments into a map. Empty or absent
// arguments become an empty map.
func parseArgs(req *mcp.CallToolRequest) (map[string]any, error) {
	if req == nil || req.Params == nil {
		return map[string]any{}, nil
	}
	raw := req.Params.Arguments
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var args map[string]any
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "invalid arguments: " + err.Error()}
	}

	return args, nil
}
