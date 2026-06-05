package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/domain"
	"github.com/mcploom/mcploom/internal/store"
)

type createResourceRequest struct {
	Name     string `json:"name"`
	URI      string `json:"uri"`
	MIMEType string `json:"mime_type"`
	Content  any    `json:"content"`
}

func (s *Server) handleListResources(c *gin.Context) {
	wsID := currentWorkspace(c)
	resources, err := s.store.ListResources(c.Request.Context(), wsID)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"resources": resources})
}

func (s *Server) handleCreateResource(c *gin.Context) {
	var req createResourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.URI = strings.TrimSpace(req.URI)
	req.MIMEType = strings.TrimSpace(req.MIMEType)
	if req.Name == "" || req.URI == "" {
		badRequest(c, "name and uri are required")
		return
	}
	wsID := currentWorkspace(c)
	var content json.RawMessage
	if req.Content != nil {
		content, _ = json.Marshal(req.Content)
	}
	r, err := s.store.CreateResource(c.Request.Context(), domain.Resource{
		WorkspaceID: wsID,
		Name:        req.Name,
		URI:         req.URI,
		MIMEType:    req.MIMEType,
		Content:     content,
	})
	if err != nil {
		serverError(c, err)
		return
	}
	s.runtime.Invalidate(wsID)
	c.JSON(http.StatusCreated, gin.H{"resource": r})
}

func (s *Server) handleDeleteResource(c *gin.Context) {
	resourceID, err := uuid.Parse(c.Param("resourceID"))
	if err != nil {
		badRequest(c, "invalid resource id")
		return
	}
	wsID := currentWorkspace(c)
	if err := s.store.DeleteResource(c.Request.Context(), wsID, resourceID); err != nil {
		if err == store.ErrNotFound {
			notFound(c, "resource not found")
			return
		}
		serverError(c, err)
		return
	}
	s.runtime.Invalidate(wsID)
	c.Status(http.StatusNoContent)
}

type createPromptRequest struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Messages    []domain.PromptMessage `json:"messages"`
	ArgsSchema  json.RawMessage        `json:"args_schema"`
}

func (s *Server) handleListPrompts(c *gin.Context) {
	wsID := currentWorkspace(c)
	prompts, err := s.store.ListPrompts(c.Request.Context(), wsID)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"prompts": prompts})
}

func (s *Server) handleCreatePrompt(c *gin.Context) {
	var req createPromptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if req.Name == "" {
		badRequest(c, "name is required")
		return
	}
	if len(req.ArgsSchema) > 0 && !json.Valid(req.ArgsSchema) {
		badRequest(c, "args_schema must be valid JSON")
		return
	}
	wsID := currentWorkspace(c)
	p, err := s.store.CreatePrompt(c.Request.Context(), domain.Prompt{
		WorkspaceID: wsID,
		Name:        req.Name,
		Description: req.Description,
		Messages:    req.Messages,
		ArgsSchema:  req.ArgsSchema,
	})
	if err != nil {
		serverError(c, err)
		return
	}
	s.runtime.Invalidate(wsID)
	c.JSON(http.StatusCreated, gin.H{"prompt": p})
}

func (s *Server) handleDeletePrompt(c *gin.Context) {
	promptID, err := uuid.Parse(c.Param("promptID"))
	if err != nil {
		badRequest(c, "invalid prompt id")
		return
	}
	wsID := currentWorkspace(c)
	if err := s.store.DeletePrompt(c.Request.Context(), wsID, promptID); err != nil {
		if err == store.ErrNotFound {
			notFound(c, "prompt not found")
			return
		}
		serverError(c, err)
		return
	}
	s.runtime.Invalidate(wsID)
	c.Status(http.StatusNoContent)
}
