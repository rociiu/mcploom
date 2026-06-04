package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	gomcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/mcploom/mcploom/internal/auth"
	"github.com/mcploom/mcploom/internal/domain"
)

// ToolSource provides the runtime with everything it needs to advertise and
// execute a workspace's tools, resources, and prompts. It is the single
// boundary between the MCP runtime and persistence/secrets, which keeps the
// runtime testable and enforces that every lookup is workspace-scoped.
type ToolSource interface {
	// ListEnabledTools returns the enabled tools for a workspace.
	ListEnabledTools(ctx context.Context, workspaceID uuid.UUID) ([]domain.Tool, error)
	// ResolveExecution returns the upstream base URL and a ready-to-use auth
	// provider for a tool. Implementations are responsible for decrypting the
	// auth profile; the runtime never sees secrets at rest.
	ResolveExecution(ctx context.Context, tool domain.Tool) (baseURL string, provider auth.AuthProvider, err error)
	// ListResources returns all resources for a workspace.
	ListResources(ctx context.Context, workspaceID uuid.UUID) ([]domain.Resource, error)
	// ListPrompts returns all prompts for a workspace.
	ListPrompts(ctx context.Context, workspaceID uuid.UUID) ([]domain.Prompt, error)
	// RecordInvocation persists analytics for a completed call (best-effort;
	// errors are ignored by the runtime).
	RecordInvocation(ctx context.Context, inv domain.ToolInvocation)
}

// ToolMetrics records process-level tool invocation counters.
type ToolMetrics interface {
	RecordToolInvocation(success bool, source string)
}

// Runtime is the multi-tenant MCP server. A single Runtime serves every
// workspace; per-workspace mcp-go servers are built lazily and cached, and
// invalidated whenever a workspace's tools change.
type Runtime struct {
	source  ToolSource
	exec    *Executor
	name    string
	ver     string
	metrics ToolMetrics

	mu    sync.Mutex
	cache map[uuid.UUID]*server.StreamableHTTPServer
}

// NewRuntime constructs a Runtime backed by source and executor.
func NewRuntime(source ToolSource, exec *Executor) *Runtime {
	return &Runtime{
		source: source,
		exec:   exec,
		name:   "mcploom",
		ver:    "0.1.0",
		cache:  make(map[uuid.UUID]*server.StreamableHTTPServer),
	}
}

// SetMetrics attaches a process-level metrics recorder to the runtime.
func (rt *Runtime) SetMetrics(metrics ToolMetrics) {
	rt.metrics = metrics
}

// Invalidate drops the cached MCP server for a workspace so it is rebuilt with
// fresh tool definitions on the next request. Call after any tool/integration
// mutation.
func (rt *Runtime) Invalidate(workspaceID uuid.UUID) {
	rt.mu.Lock()
	delete(rt.cache, workspaceID)
	rt.mu.Unlock()
}

// HandlerFor returns the streamable-HTTP MCP handler for a workspace, building
// and caching it if necessary.
func (rt *Runtime) HandlerFor(ctx context.Context, workspaceID uuid.UUID) (*server.StreamableHTTPServer, error) {
	rt.mu.Lock()
	if h, ok := rt.cache[workspaceID]; ok {
		rt.mu.Unlock()
		return h, nil
	}
	rt.mu.Unlock()

	h, err := rt.build(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	rt.mu.Lock()
	rt.cache[workspaceID] = h
	rt.mu.Unlock()
	return h, nil
}

// build constructs a fresh mcp-go server for a workspace's enabled tools,
// resources, and prompts.
func (rt *Runtime) build(ctx context.Context, workspaceID uuid.UUID) (*server.StreamableHTTPServer, error) {
	tools, err := rt.source.ListEnabledTools(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("mcp: list tools: %w", err)
	}

	srv := server.NewMCPServer(rt.name, rt.ver,
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(false, false),
		server.WithPromptCapabilities(false),
		server.WithRecovery(),
		server.WithPaginationLimit(100),
	)

	for _, tool := range tools {
		schema := tool.InputSchema
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		def := gomcp.NewToolWithRawSchema(tool.Name, tool.Description, schema)
		if tool.OutputSchema != nil && len(tool.OutputSchema) > 0 {
			srv.AddTool(def, rt.handlerFor(workspaceID, tool, string(tool.OutputSchema)))
		} else {
			srv.AddTool(def, rt.handlerFor(workspaceID, tool, ""))
		}
	}

	resources, err := rt.source.ListResources(ctx, workspaceID)
	if err == nil {
		for _, r := range resources {
			mcpRes := gomcp.NewResource(r.URI, r.Name,
				gomcp.WithResourceDescription(r.Description),
				gomcp.WithMIMEType(r.MIMEType),
			)
			srv.AddResource(mcpRes, rt.makeResourceHandler(workspaceID, r))
		}
	}

	prompts, err := rt.source.ListPrompts(ctx, workspaceID)
	if err == nil {
		for _, p := range prompts {
			opts := []gomcp.PromptOption{gomcp.WithPromptDescription(p.Description)}
			if p.ArgsSchema != nil && len(p.ArgsSchema) > 0 {
				var args []gomcp.PromptArgument
				if err := json.Unmarshal(p.ArgsSchema, &args); err == nil {
					for _, arg := range args {
						argOpts := []gomcp.ArgumentOption{gomcp.ArgumentDescription(arg.Description)}
						if arg.Required {
							argOpts = append(argOpts, gomcp.RequiredArgument())
						}
						opts = append(opts, gomcp.WithArgument(arg.Name, argOpts...))
					}
				}
			}
			mcpPrompt := gomcp.NewPrompt(p.Name, opts...)
			srv.AddPrompt(mcpPrompt, rt.makePromptHandler(workspaceID, p))
		}
	}

	return server.NewStreamableHTTPServer(srv, server.WithStateLess(true)), nil
}

// contextKey is the type for context values used by the runtime.
type contextKey string

const keyIDContextKey contextKey = "keyID"

// WithKeyID returns a child context with the endpoint key ID stored.
func WithKeyID(ctx context.Context, keyID uuid.UUID) context.Context {
	return context.WithValue(ctx, keyIDContextKey, keyID)
}

// getKeyID extracts the endpoint key ID from context, or nil if not set.
func getKeyID(ctx context.Context) uuid.UUID {
	if v := ctx.Value(keyIDContextKey); v != nil {
		if id, ok := v.(uuid.UUID); ok {
			return id
		}
	}
	return uuid.Nil
}

// handlerFor returns the mcp-go tool handler that executes a single tool by
// calling its upstream REST endpoint.
func (rt *Runtime) handlerFor(workspaceID uuid.UUID, tool domain.Tool, outputSchemaStr string) server.ToolHandlerFunc {
	return func(ctx context.Context, req gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
		baseURL, provider, err := rt.source.ResolveExecution(ctx, tool)
		if err != nil {
			rt.recordToolMetric(false)
			errResult := gomcp.NewToolResultError(fmt.Sprintf("mcploom: resolve execution: %v", err))
			errResult.IsError = true
			return errResult, nil
		}

		res, err := rt.exec.Execute(ctx, Invocation{
			BaseURL: baseURL,
			Tool:    tool,
			Auth:    provider,
			Args:    req.GetArguments(),
			KeyID:   getKeyID(ctx),
		})

		inv := domain.ToolInvocation{
			WorkspaceID: workspaceID,
			KeyID:       getKeyID(ctx),
			ToolID:      tool.ID,
			ToolName:    tool.Name,
			CreatedAt:   time.Now().UTC(),
		}
		if err != nil {
			inv.Success = false
			inv.Error = err.Error()
			rt.source.RecordInvocation(ctx, inv)
			rt.recordToolMetric(false)
			errResult := gomcp.NewToolResultError(fmt.Sprintf("mcploom: upstream call failed: %v", err))
			errResult.IsError = true
			return errResult, nil
		}

		inv.StatusCode = res.StatusCode
		inv.Success = res.Success()
		inv.LatencyMS = res.LatencyMS
		rt.source.RecordInvocation(ctx, inv)
		rt.recordToolMetric(inv.Success)

		payload := res.RawBody
		if len(res.Body) > 0 {
			payload = string(res.Body)
		}
		if !res.Success() {
			errResult := gomcp.NewToolResultError(fmt.Sprintf("upstream returned HTTP %d: %s", res.StatusCode, payload))
			errResult.IsError = true
			return errResult, nil
		}

		if outputSchemaStr != "" && res.Body != nil {
			structured, err := gomcp.NewToolResultJSON(json.RawMessage(payload))
			if err == nil {
				return structured, nil
			}
		}
		return gomcp.NewToolResultText(payload), nil
	}
}

func (rt *Runtime) recordToolMetric(success bool) {
	if rt.metrics != nil {
		rt.metrics.RecordToolInvocation(success, "mcp")
	}
}

// makeResourceHandler returns a resource handler that serves static content.
func (rt *Runtime) makeResourceHandler(wsID uuid.UUID, r domain.Resource) server.ResourceHandlerFunc {
	return func(ctx context.Context, request gomcp.ReadResourceRequest) ([]gomcp.ResourceContents, error) {
		if r.Content != nil {
			text := string(r.Content)
			return []gomcp.ResourceContents{gomcp.TextResourceContents{
				URI:      r.URI,
				MIMEType: r.MIMEType,
				Text:     text,
			}}, nil
		}
		return nil, fmt.Errorf("resource %q has no static content", r.URI)
	}
}

// makePromptHandler returns a prompt handler that renders variable substitution.
func (rt *Runtime) makePromptHandler(wsID uuid.UUID, p domain.Prompt) server.PromptHandlerFunc {
	return func(ctx context.Context, request gomcp.GetPromptRequest) (*gomcp.GetPromptResult, error) {
		args := request.Params.Arguments
		rendered := make([]gomcp.PromptMessage, 0, len(p.Messages))
		for _, msg := range p.Messages {
			text := substituteTemplate(msg.Content.Text, args)
			role := gomcp.RoleUser
			if msg.Role == domain.PromptRoleAssistant {
				role = gomcp.RoleAssistant
			}
			rendered = append(rendered, gomcp.PromptMessage{
				Role:    role,
				Content: gomcp.TextContent{Text: text},
			})
		}
		return gomcp.NewGetPromptResult(p.Description, rendered), nil
	}
}

// substituteTemplate renders {{.key}} placeholders in text using string args.
func substituteTemplate(text string, args map[string]string) string {
	for k, v := range args {
		placeholder := "{{." + k + "}}"
		text = strings.ReplaceAll(text, placeholder, v)
	}
	return text
}
