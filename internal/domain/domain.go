// Package domain defines the core entities of MCPLoom. These types are
// persistence- and transport-agnostic so that the same model can be reused by
// the HTTP API, the MCP runtime, and (in the future) alternative source
// connectors such as GraphQL or gRPC.
package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// User represents a human account.
type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Workspace represents a company/team. It is the unit of tenancy: every other
// resource is scoped to exactly one workspace.
type Workspace struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	OwnerID   uuid.UUID `json:"owner_id"`
	CreatedAt time.Time `json:"created_at"`
}

// Role is a member's permission level within a workspace.
type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

// Rank returns a comparable privilege level (higher = more privileged).
func (r Role) Rank() int {
	switch r {
	case RoleOwner:
		return 3
	case RoleAdmin:
		return 2
	case RoleMember:
		return 1
	default:
		return 0
	}
}

// AtLeast reports whether r is at least as privileged as min.
func (r Role) AtLeast(min Role) bool { return r.Rank() >= min.Rank() }

// Member is a user's membership in a workspace.
type Member struct {
	UserID   uuid.UUID `json:"user_id"`
	Email    string    `json:"email"`
	Name     string    `json:"name"`
	Role     Role      `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

// Invitation is a pending invite for an email to join a workspace.
type Invitation struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	Email       string     `json:"email"`
	Role        Role       `json:"role"`
	InvitedBy   *uuid.UUID `json:"invited_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	AcceptedAt  *time.Time `json:"accepted_at,omitempty"`
}

// SourceType identifies the kind of upstream system an integration wraps.
// Today only REST (via OpenAPI/Swagger) is implemented, but the runtime is
// designed so that additional source types can be added without refactoring.
type SourceType string

const (
	SourceREST    SourceType = "rest"    // OpenAPI 3.x / Swagger 2.0
	SourceGraphQL SourceType = "graphql" // roadmap
	SourceGRPC    SourceType = "grpc"    // roadmap
	SourceSOAP    SourceType = "soap"    // roadmap
)

// Integration represents a customer API that MCPLoom exposes as MCP tools.
type Integration struct {
	ID          uuid.UUID       `json:"id"`
	WorkspaceID uuid.UUID       `json:"workspace_id"`
	Name        string          `json:"name"`
	SourceType  SourceType      `json:"source_type"`
	BaseURL     string          `json:"base_url"`
	OpenAPISpec json.RawMessage `json:"-"` // raw spec, not echoed to clients by default
	// SpecURL is the source URL the spec was imported from, if any. It enables
	// on-demand re-sync and drift detection. Empty for paste/file imports.
	SpecURL string `json:"spec_url,omitempty"`
	// SpecSyncedAt is when the spec was last imported/re-synced.
	SpecSyncedAt *time.Time `json:"spec_synced_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// AuthType enumerates the supported outbound authentication strategies.
type AuthType string

const (
	AuthAPIKey              AuthType = "api_key"
	AuthBearer              AuthType = "bearer"
	AuthBasic               AuthType = "basic"
	AuthOAuth2Client        AuthType = "oauth2_client_credentials"
	AuthOAuth2Authorization AuthType = "oauth2_authorization_code"
	AuthCustomHeader        AuthType = "custom_header"
	AuthNone                AuthType = "none"
)

// AuthProfile holds the authentication configuration for an integration. The
// ConfigJSON payload is encrypted at rest (AES-256-GCM) because it contains
// secrets such as API keys and client secrets.
type AuthProfile struct {
	ID            uuid.UUID `json:"id"`
	IntegrationID uuid.UUID `json:"integration_id"`
	Type          AuthType  `json:"type"`
	// ConfigJSON is the decrypted configuration. It is only ever populated
	// server-side and is never serialized back to API clients.
	ConfigJSON json.RawMessage `json:"-"`
}

// MCPEndpoint is the publicly addressable MCP server for a workspace.
type MCPEndpoint struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	PublicID    string    `json:"public_id"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
}

// EndpointKey is an API key that authenticates requests to a workspace's public
// MCP endpoint. Only the hash is persisted; the plaintext is returned once at
// creation and never again.
type EndpointKey struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	Name        string     `json:"name"`
	Prefix      string     `json:"prefix"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
}

// Active reports whether the key has not been revoked.
func (k EndpointKey) Active() bool { return k.RevokedAt == nil }

// HTTPMethod is a normalized HTTP verb.
type HTTPMethod string

// Tool is a generated MCP tool derived from a single API operation.
type Tool struct {
	ID            uuid.UUID  `json:"id"`
	WorkspaceID   uuid.UUID  `json:"workspace_id"`
	IntegrationID uuid.UUID  `json:"integration_id"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	Enabled       bool       `json:"enabled"`
	Method        HTTPMethod `json:"method"`
	// PathTemplate is the operation path with placeholders, e.g. "/users/{id}".
	PathTemplate string `json:"path_template"`
	// InputSchema is the JSON Schema describing the tool's arguments.
	InputSchema json.RawMessage `json:"input_schema"`
	// OutputSchema is the JSON Schema describing the successful response.
	OutputSchema json.RawMessage `json:"output_schema,omitempty"`
	// ParamLocations maps each input property name to where it belongs in the
	// outbound HTTP request (path, query, header, or body).
	ParamLocations map[string]ParamLocation `json:"param_locations"`
	// RequestTemplate carries source-specific request-building instructions.
	// Empty for REST (the executor uses method/path/param_locations); for
	// GraphQL it holds {"kind":"graphql","document":"..."}.
	RequestTemplate json.RawMessage `json:"request_template,omitempty"`
	// Tags are free-form labels for grouping/filtering tools.
	Tags []string `json:"tags,omitempty"`
	// ToolSet is a named group label ("core", "admin-only") for filtering.
	ToolSet string `json:"tool_set,omitempty"`
	// ResponseShape carries per-tool response shaping instructions.
	ResponseShape *ResponseShape `json:"response_shape,omitempty"`
	// Retry specifies retry behaviour for this tool's upstream calls.
	Retry     *RetryConfig `json:"retry,omitempty"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// ParamLocation describes where a tool argument is placed in the HTTP request.
type ParamLocation string

const (
	ParamPath   ParamLocation = "path"
	ParamQuery  ParamLocation = "query"
	ParamHeader ParamLocation = "header"
	ParamBody   ParamLocation = "body"
)

// ToolInvocation records a single execution of a tool for analytics.
type ToolInvocation struct {
	ID            uuid.UUID `json:"id"`
	WorkspaceID   uuid.UUID `json:"workspace_id"`
	KeyID         uuid.UUID `json:"key_id,omitempty"`
	IntegrationID uuid.UUID `json:"integration_id,omitempty"`
	ToolID        uuid.UUID `json:"tool_id"`
	ToolName      string    `json:"tool_name"`
	StatusCode    int       `json:"status_code"`
	Success       bool      `json:"success"`
	LatencyMS     int64     `json:"latency_ms"`
	Error         string    `json:"error,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// AlertConfig defines thresholds for error-spike alerting.
type AlertConfig struct {
	// ErrorRateThreshold is the fraction of errors (e.g. 0.1 = 10% errors) in a
	// sliding window that triggers an alert.
	ErrorRateThreshold float64 `json:"error_rate_threshold,omitempty"`
	// MinRequests is the minimum number of requests in a window before alerting.
	MinRequests int `json:"min_requests,omitempty"`
	// WindowSeconds is the sliding window duration in seconds.
	WindowSeconds int `json:"window_seconds,omitempty"`
}

// Alert records a triggered alert for a workspace.
type Alert struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	KeyID       uuid.UUID `json:"key_id,omitempty"`
	ToolName    string    `json:"tool_name,omitempty"`
	Type        string    `json:"type"` // "error_rate" | "latency"
	Message     string    `json:"message"`
	FiredAt     time.Time `json:"fired_at"`
}

// UsageByKey aggregates invocation counts per endpoint key.
type UsageByKey struct {
	KeyID        uuid.UUID `json:"key_id"`
	KeyPrefix    string    `json:"key_prefix"`
	TotalCalls   int64     `json:"total_calls"`
	ErrorCount   int64     `json:"error_count"`
	SuccessRate  float64   `json:"success_rate"`
	AvgLatencyMS float64   `json:"avg_latency_ms"`
}

// ResponseShape carries per-tool response shaping instructions to control
// token usage and agent context budget.
type ResponseShape struct {
	// MaxTokens limits how many tokens of the response body are retained
	// (approximate; applied by truncating JSON arrays after a byte limit).
	MaxTokens int `json:"max_tokens,omitempty"`
	// TimeoutMs overrides the default 30s executor timeout for this tool.
	TimeoutMs int `json:"timeout_ms,omitempty"`
	// JSONPath extracts only the matching subtree from the JSON response
	// body (e.g. "$.data.items"). Empty means return the whole body.
	JSONPath string `json:"jsonpath,omitempty"`
	// StripFields removes the given top-level keys from the JSON response
	// object (e.g. ["metadata", "extra"]). Empty means no stripping.
	StripFields []string `json:"strip_fields,omitempty"`
}

// RetryConfig specifies retry behaviour for a tool's upstream calls.
type RetryConfig struct {
	// MaxAttempts is the maximum number of attempts (including the initial).
	// A value of 0 or 1 means no retries.
	MaxAttempts int `json:"max_attempts,omitempty"`
	// OnStatusCodes retry on these HTTP status codes (default: 429, 500, 502, 503, 504).
	OnStatusCodes []int `json:"on_status_codes,omitempty"`
	// InitialDelayMs is the wait before the first retry.
	InitialDelayMs int `json:"initial_delay_ms,omitempty"`
}

// Resource is a named, URI-addressable piece of read-only data exposed to MCP
// clients. Agents can read it with the resources/read MCP method.
type Resource struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	// URI is the addressable URI for this resource, e.g. "mcploom://users/list".
	URI      string `json:"uri"`
	MIMEType string `json:"mime_type,omitempty"`
	// ArgsSchema describes the input parameters for this resource (for
	// templated/dynamic resources). nil means no arguments required.
	ArgsSchema json.RawMessage `json:"args_schema,omitempty"`
	// Content holds the static content of the resource. For dynamic resources
	// the handler fetches/upstreams at call time; Content is nil in that case.
	Content   json.RawMessage `json:"content,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// Prompt is a named prompt template exposed to MCP clients. Agents can call
// prompts/get to retrieve rendered messages with arguments substituted.
type Prompt struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	// Messages is the prompt template. Each message may contain variable
	// placeholders (e.g. {{.workspace_name}}) rendered at get-prompt time.
	Messages   []PromptMessage `json:"messages"`
	ArgsSchema json.RawMessage `json:"args_schema,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

// PromptMessage is a single message in a prompt template.
type PromptMessage struct {
	Role    PromptRole `json:"role"`
	Content Content    `json:"content"`
}

// Content is a tagged union of TextContent, ImageContent, AudioContent, or
// EmbeddedResource — represented here as ajson.RawMessage for simplicity.
type Content struct {
	Text  string `json:"text,omitempty"`
	Image string `json:"image,omitempty"`
}

// PromptRole is the sender of a prompt message (user/assistant/system).
type PromptRole string

const (
	PromptRoleUser      PromptRole = "user"
	PromptRoleAssistant PromptRole = "assistant"
	PromptRoleSystem    PromptRole = "system"
)

// AuditLog records security-relevant events within a workspace.
type AuditLog struct {
	ID          uuid.UUID       `json:"id"`
	WorkspaceID uuid.UUID       `json:"workspace_id"`
	ActorID     *uuid.UUID      `json:"actor_id,omitempty"`
	Action      string          `json:"action"`
	Target      string          `json:"target,omitempty"`
	Metadata    json.RawMessage `json:"metadata,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}
