// Package connector defines the extension seam between an upstream "source"
// (today: a REST API described by OpenAPI/Swagger) and MCPLoom's MCP runtime.
//
// Every source type — REST now, GraphQL/gRPC/SOAP/Database/Webhook on the
// roadmap — implements Parser to translate its native description into a
// uniform set of ToolBlueprints. The runtime and the rest of the system only
// ever see ToolBlueprints, so adding a new source type requires implementing
// this one interface and registering it; no changes to storage, the MCP
// runtime, or the dashboard are needed.
package connector

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mcploom/mcploom/internal/domain"
)

// ToolBlueprint is a source-agnostic description of a single callable tool.
// It is everything the runtime needs to (a) advertise the tool over MCP and
// (b) execute it against the upstream system.
type ToolBlueprint struct {
	Name           string                          `json:"name"`
	Description    string                          `json:"description"`
	Method         domain.HTTPMethod               `json:"method"`
	PathTemplate   string                          `json:"path_template"`
	InputSchema    json.RawMessage                 `json:"input_schema"`
	OutputSchema   json.RawMessage                 `json:"output_schema,omitempty"`
	ParamLocations map[string]domain.ParamLocation `json:"param_locations"`
	// RequestTemplate carries source-specific request-building instructions
	// (empty for REST; GraphQL stores its operation document here).
	RequestTemplate json.RawMessage `json:"request_template,omitempty"`
}

// Spec is the result of parsing a source description.
type Spec struct {
	Title   string          `json:"title"`
	Version string          `json:"version"`
	BaseURL string          `json:"base_url"`
	Tools   []ToolBlueprint `json:"tools"`
}

// Parser turns a raw source description into a Spec of ToolBlueprints.
type Parser interface {
	// SourceType reports which domain.SourceType this parser handles.
	SourceType() domain.SourceType
	// Parse decodes raw bytes (e.g. an OpenAPI document) into a Spec.
	Parse(ctx context.Context, raw []byte) (*Spec, error)
}

// Registry resolves a Parser by source type. It is the dependency-injection
// point that lets new source types be wired in at startup.
type Registry struct {
	parsers map[domain.SourceType]Parser
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{parsers: make(map[domain.SourceType]Parser)}
}

// Register adds a parser, replacing any existing parser for its source type.
func (r *Registry) Register(p Parser) {
	r.parsers[p.SourceType()] = p
}

// Get returns the parser for a source type, or an error if none is registered.
func (r *Registry) Get(t domain.SourceType) (Parser, error) {
	p, ok := r.parsers[t]
	if !ok {
		return nil, fmt.Errorf("connector: no parser registered for source type %q", t)
	}
	return p, nil
}
