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
	CreatedAt   time.Time       `json:"created_at"`
}

// AuthType enumerates the supported outbound authentication strategies.
type AuthType string

const (
	AuthAPIKey       AuthType = "api_key"
	AuthBearer       AuthType = "bearer"
	AuthBasic        AuthType = "basic"
	AuthOAuth2Client AuthType = "oauth2_client_credentials"
	AuthCustomHeader AuthType = "custom_header"
	AuthNone         AuthType = "none"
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
	CreatedAt      time.Time                `json:"created_at"`
	UpdatedAt      time.Time                `json:"updated_at"`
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
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	ToolID      uuid.UUID `json:"tool_id"`
	ToolName    string    `json:"tool_name"`
	StatusCode  int       `json:"status_code"`
	Success     bool      `json:"success"`
	LatencyMS   int64     `json:"latency_ms"`
	Error       string    `json:"error,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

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
