package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	gomcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/mcploom/mcploom/internal/auth"
	"github.com/mcploom/mcploom/internal/domain"
)

// ToolSource provides the runtime with everything it needs to advertise and
// execute a workspace's tools. It is the single boundary between the MCP
// runtime and persistence/secrets, which keeps the runtime testable and
// enforces that every lookup is workspace-scoped.
type ToolSource interface {
	// ListEnabledTools returns the enabled tools for a workspace.
	ListEnabledTools(ctx context.Context, workspaceID uuid.UUID) ([]domain.Tool, error)
	// ResolveExecution returns the upstream base URL and a ready-to-use auth
	// provider for a tool. Implementations are responsible for decrypting the
	// auth profile; the runtime never sees secrets at rest.
	ResolveExecution(ctx context.Context, tool domain.Tool) (baseURL string, provider auth.AuthProvider, err error)
	// RecordInvocation persists analytics for a completed call (best-effort;
	// errors are ignored by the runtime).
	RecordInvocation(ctx context.Context, inv domain.ToolInvocation)
}

// ToolMetrics records process-level tool invocation counters.
type ToolMetrics interface {
	RecordToolInvocation(success bool)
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

// build constructs a fresh mcp-go server for a workspace's enabled tools.
func (rt *Runtime) build(ctx context.Context, workspaceID uuid.UUID) (*server.StreamableHTTPServer, error) {
	tools, err := rt.source.ListEnabledTools(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("mcp: list tools: %w", err)
	}

	srv := server.NewMCPServer(rt.name, rt.ver,
		server.WithToolCapabilities(true),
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

	// Stateless mode: each HTTP request is self-contained, which is what we
	// want for a horizontally-scalable, multi-tenant gateway.
	return server.NewStreamableHTTPServer(srv, server.WithStateLess(true)), nil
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
		})

		inv := domain.ToolInvocation{
			WorkspaceID: workspaceID,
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
		rt.metrics.RecordToolInvocation(success)
	}
}
