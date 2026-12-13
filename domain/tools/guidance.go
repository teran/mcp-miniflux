package tools

// Guidance scheme and resource URIs (M08/M09/N48).
//
// These namespaced self-describing guidance resource URIs live here in the
// tools package (single source of truth) because go-arch-lint forbids domain
// subpackages from importing one another — so the constants cannot live in a
// separate domain/guidance package that both domain/tools and the resources
// layer import. Instead, domain/tools declares them and the resources layer
// (infrastructure/mcp) imports domain/tools to reference the same constants, so
// the tool descriptions and the resources they point to cannot drift.
const (
	// guidanceScheme is the namespaced scheme under which every guidance
	// resource is exposed (mcp-miniflux://guidance/<name>).
	guidanceScheme = "mcp-miniflux://guidance/"

	// GuidanceOverview names the server-overview guidance resource.
	GuidanceOverview = guidanceScheme + "overview"
	// GuidanceTools names the tool-grouping-model guidance resource.
	GuidanceTools = guidanceScheme + "tools"
	// GuidanceSecurity names the security-model guidance resource.
	GuidanceSecurity = guidanceScheme + "security"
	// GuidanceOperations names the operational-notes guidance resource.
	GuidanceOperations = guidanceScheme + "operations"
)
