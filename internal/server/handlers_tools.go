package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/auth"
	"github.com/mcploom/mcploom/internal/domain"
	"github.com/mcploom/mcploom/internal/mcp"
	"github.com/mcploom/mcploom/internal/store"
)

func (s *Server) handleListTools(c *gin.Context) {
	limit, offset := pageParams(c)
	tools, err := s.store.ListTools(c.Request.Context(), currentWorkspace(c), c.Query("q"), limit, offset)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tools": tools})
}

func (s *Server) handleGetTool(c *gin.Context) {
	toolID, err := uuid.Parse(c.Param("toolID"))
	if err != nil {
		badRequest(c, "invalid tool id")
		return
	}
	tool, err := s.store.GetTool(c.Request.Context(), currentWorkspace(c), toolID)
	if err != nil {
		notFound(c, "tool not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"tool": tool})
}

// handleDeleteTool removes a single tool and refreshes the live MCP server.
func (s *Server) handleDeleteTool(c *gin.Context) {
	toolID, err := uuid.Parse(c.Param("toolID"))
	if err != nil {
		badRequest(c, "invalid tool id")
		return
	}
	wsID := currentWorkspace(c)
	tool, err := s.store.GetTool(c.Request.Context(), wsID, toolID)
	if err != nil {
		notFound(c, "tool not found")
		return
	}
	if err := s.store.DeleteTool(c.Request.Context(), wsID, toolID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "tool not found")
			return
		}
		serverError(c, err)
		return
	}
	s.runtime.Invalidate(wsID)
	s.auditCtx(c, auditToolDeleted, tool.Name, nil)
	c.Status(http.StatusNoContent)
}

type updateToolRequest struct {
	Name          *string               `json:"name"`
	Description   *string               `json:"description"`
	Enabled       *bool                 `json:"enabled"`
	Tags          *[]string             `json:"tags"`
	ToolSet       *string               `json:"tool_set"`
	ResponseShape *domain.ResponseShape `json:"response_shape"`
	Retry         *domain.RetryConfig   `json:"retry"`
}

func (s *Server) handleUpdateTool(c *gin.Context) {
	toolID, err := uuid.Parse(c.Param("toolID"))
	if err != nil {
		badRequest(c, "invalid tool id")
		return
	}
	var req updateToolRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid request body")
		return
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			badRequest(c, "tool name cannot be blank")
			return
		}
		req.Name = &name
	}
	if req.ToolSet != nil {
		toolSet := strings.TrimSpace(*req.ToolSet)
		req.ToolSet = &toolSet
	}
	if req.Tags != nil {
		tags := make([]string, 0, len(*req.Tags))
		seen := map[string]struct{}{}
		for _, tag := range *req.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			if _, ok := seen[tag]; ok {
				continue
			}
			seen[tag] = struct{}{}
			tags = append(tags, tag)
		}
		req.Tags = &tags
	}
	if req.Retry != nil {
		if req.Retry.MaxAttempts < 0 || req.Retry.InitialDelayMs < 0 {
			badRequest(c, "retry values cannot be negative")
			return
		}
	}

	tool, err := s.store.UpdateTool(c.Request.Context(), currentWorkspace(c), toolID, store.ToolUpdate{
		Name:          req.Name,
		Description:   req.Description,
		Enabled:       req.Enabled,
		Tags:          req.Tags,
		ToolSet:       req.ToolSet,
		ResponseShape: req.ResponseShape,
		Retry:         req.Retry,
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(c, "tool not found")
			return
		}
		serverError(c, err)
		return
	}
	// Any change to a tool (name, description, enabled) affects the live MCP
	// server, so invalidate the cached runtime.
	s.runtime.Invalidate(currentWorkspace(c))
	s.auditCtx(c, auditToolUpdated, tool.Name, gin.H{"enabled": tool.Enabled})
	c.JSON(http.StatusOK, gin.H{"tool": tool})
}

type runToolRequest struct {
	Arguments map[string]any `json:"arguments"`
}

// handleRunTool powers the "Run Tool" API-testing feature and the Playground:
// it executes a single tool against the upstream API and returns the full
// request/response trace, status, and latency.
func (s *Server) handleRunTool(c *gin.Context) {
	toolID, err := uuid.Parse(c.Param("toolID"))
	if err != nil {
		badRequest(c, "invalid tool id")
		return
	}
	var req runToolRequest
	if !bindOptionalJSON(c, &req) {
		return
	}
	if req.Arguments == nil {
		req.Arguments = map[string]any{}
	}

	wsID := currentWorkspace(c)
	tool, err := s.store.GetTool(c.Request.Context(), wsID, toolID)
	if err != nil {
		notFound(c, "tool not found")
		return
	}

	// Tag the context with the caller's identity so the authorization-code auth
	// provider (if configured) can pick this user's token.
	ctx := auth.WithUserID(c.Request.Context(), currentUser(c).String())

	baseURL, provider, err := s.store.ResolveExecution(ctx, tool)
	if err != nil {
		serverError(c, err)
		return
	}

	result, err := s.executor.Execute(ctx, mcp.Invocation{
		BaseURL: baseURL,
		Tool:    tool,
		Auth:    provider,
		Args:    req.Arguments,
	})

	// Record the invocation for analytics regardless of outcome.
	inv := toolInvocationFor(wsID, tool)
	if err != nil {
		inv.Success = false
		inv.Error = err.Error()
		s.store.RecordInvocation(c.Request.Context(), inv)
		s.metrics.RecordToolInvocation(false, "dashboard")
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	inv.StatusCode = result.StatusCode
	inv.Success = result.Success()
	inv.LatencyMS = result.LatencyMS
	s.store.RecordInvocation(c.Request.Context(), inv)
	s.metrics.RecordToolInvocation(inv.Success, "dashboard")

	c.JSON(http.StatusOK, gin.H{"result": result})
}

// toolInvocationFor builds an analytics record skeleton for a tool execution.
func toolInvocationFor(workspaceID uuid.UUID, tool domain.Tool) domain.ToolInvocation {
	return domain.ToolInvocation{
		WorkspaceID:   workspaceID,
		IntegrationID: tool.IntegrationID,
		ToolID:        tool.ID,
		ToolName:      tool.Name,
		CreatedAt:     time.Now().UTC(),
	}
}
