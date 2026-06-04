// Package mcp contains MCPLoom's dynamic, multi-tenant MCP runtime.
//
// The runtime never generates or hosts a separate MCP server per customer.
// Instead, a single process serves every workspace: when a tool is invoked it
// loads the tool's blueprint and auth configuration, constructs an HTTP request
// to the upstream REST API, injects authentication, executes the call, and
// returns the response.
//
// This file implements the Executor — the step that turns a resolved tool plus
// its arguments into an outbound HTTP call. It has no knowledge of storage or
// the MCP wire protocol, which keeps it trivially testable and reusable by the
// "Run Tool" API-testing feature and the Playground.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/auth"
	"github.com/mcploom/mcploom/internal/domain"
)

// maxResponseBytes caps how much of an upstream response we read into memory.
const maxResponseBytes = 8 << 20 // 8 MiB

// Executor performs the outbound HTTP request for a tool invocation.
type Executor struct {
	client *http.Client
}

// ExecutorOption customizes an Executor.
type ExecutorOption func(*Executor)

// WithHTTPClient replaces the executor's HTTP client (e.g. an SSRF-guarded one).
func WithHTTPClient(c *http.Client) ExecutorOption {
	return func(e *Executor) { e.client = c }
}

// NewExecutor returns an Executor with a sane default timeout.
func NewExecutor(timeout time.Duration, opts ...ExecutorOption) *Executor {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	e := &Executor{client: &http.Client{Timeout: timeout}}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

// Invocation is a fully-resolved request to execute one tool.
type Invocation struct {
	BaseURL string
	Tool    domain.Tool
	Auth    auth.AuthProvider
	Args    map[string]any
	// KeyID is the endpoint key used to authenticate the call (for analytics attribution).
	KeyID uuid.UUID
}

// Result captures everything needed by analytics, API testing, and the
// Playground.
type Result struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers"`
	Body       json.RawMessage   `json:"body"`
	// RawBody preserves the response when it is not valid JSON.
	RawBody   string `json:"raw_body,omitempty"`
	LatencyMS int64  `json:"latency_ms"`
	// Request echoes what MCPLoom sent upstream (with secrets redacted) so the
	// dashboard can show it.
	Request RequestTrace `json:"request"`
	// KeyID is the endpoint key used to authenticate the call (for analytics attribution).
	KeyID uuid.UUID `json:"key_id,omitempty"`
}

// RequestTrace is a redacted view of the outbound request for display.
type RequestTrace struct {
	Method string            `json:"method"`
	URL    string            `json:"url"`
	Header map[string]string `json:"headers"`
	Body   string            `json:"body,omitempty"`
}

// Success reports whether the upstream returned a 2xx status.
func (r *Result) Success() bool { return r.StatusCode >= 200 && r.StatusCode < 300 }

// Execute builds, authenticates, and performs the HTTP request for inv,
// with optional retry and per-tool timeout overrides.
func (e *Executor) Execute(ctx context.Context, inv Invocation) (*Result, error) {
	retry := inv.Tool.Retry
	if retry == nil {
		return e.executeOnce(ctx, inv)
	}
	if retry.MaxAttempts <= 1 {
		return e.executeOnce(ctx, inv)
	}

	defaultCodes := []int{429, 500, 502, 503, 504}
	codes := retry.OnStatusCodes
	if len(codes) == 0 {
		codes = defaultCodes
	}
	delay := time.Duration(retry.InitialDelayMs) * time.Millisecond
	if delay <= 0 {
		delay = 200 * time.Millisecond
	}

	var lastErr error
	for attempt := 1; attempt <= retry.MaxAttempts; attempt++ {
		result, err := e.executeOnce(ctx, inv)
		if err == nil {
			if !isRetryableStatus(result.StatusCode, codes) {
				return result, nil
			}
			lastErr = fmt.Errorf("upstream returned %d", result.StatusCode)
		} else {
			lastErr = err
		}
		if attempt < retry.MaxAttempts {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
				delay = delay * 3 / 2
			}
		}
	}
	return nil, lastErr
}

// executeOnce performs a single HTTP request, honouring per-tool timeout overrides.
func (e *Executor) executeOnce(ctx context.Context, inv Invocation) (*Result, error) {
	timeout := e.client.Timeout
	if inv.Tool.ResponseShape != nil && inv.Tool.ResponseShape.TimeoutMs > 0 {
		override := time.Duration(inv.Tool.ResponseShape.TimeoutMs) * time.Millisecond
		if override < timeout {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, override)
			defer cancel()
		}
	}

	method := string(inv.Tool.Method)
	if method == "" {
		method = http.MethodGet
	}

	var (
		endpoint   string
		body       []byte
		headerArgs map[string]string
		err        error
	)
	if doc, ok := graphqlDocument(inv.Tool.RequestTemplate); ok {
		method = http.MethodPost
		endpoint = strings.TrimRight(inv.BaseURL, "/")
		body, err = json.Marshal(map[string]any{"query": doc, "variables": orEmptyObject(inv.Args)})
		if err != nil {
			return nil, fmt.Errorf("mcp: marshal graphql body: %w", err)
		}
	} else {
		endpoint, body, headerArgs, err = e.buildURLAndBody(inv)
		if err != nil {
			return nil, err
		}
	}

	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("mcp: build request: %w", err)
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headerArgs {
		req.Header.Set(k, v)
	}

	if inv.Auth != nil {
		if err := inv.Auth.Apply(ctx, req); err != nil {
			return nil, fmt.Errorf("mcp: apply auth: %w", err)
		}
	}

	trace := RequestTrace{
		Method: req.Method,
		URL:    req.URL.String(),
		Header: redactHeaders(req.Header),
		Body:   string(body),
	}

	start := time.Now()
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mcp: upstream request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("mcp: read response: %w", err)
	}
	latency := time.Since(start).Milliseconds()

	result := &Result{
		StatusCode: resp.StatusCode,
		Headers:    flattenHeaders(resp.Header),
		LatencyMS:  latency,
		Request:    trace,
	}
	if json.Valid(raw) {
		result.Body = json.RawMessage(raw)
	} else {
		result.RawBody = string(raw)
	}

	if inv.Tool.ResponseShape != nil {
		out := applyShaping(raw, parseShaping(inv.Tool.ResponseShape))
		if json.Valid(out) {
			result.Body = out
		}
	}

	return result, nil
}

func isRetryableStatus(code int, codes []int) bool {
	for _, c := range codes {
		if c == code {
			return true
		}
	}
	return false
}

// buildURLAndBody assembles the endpoint URL (path substitution + query) and
// the JSON request body, and returns header arguments separately.
func (e *Executor) buildURLAndBody(inv Invocation) (endpoint string, body []byte, headerArgs map[string]string, err error) {
	base := strings.TrimRight(inv.BaseURL, "/")
	path := inv.Tool.PathTemplate

	query := url.Values{}
	bodyObj := map[string]any{}
	headerArgs = map[string]string{}

	for name, loc := range inv.Tool.ParamLocations {
		val, ok := inv.Args[name]
		if !ok {
			continue
		}
		switch loc {
		case domain.ParamPath:
			placeholder := "{" + name + "}"
			path = strings.ReplaceAll(path, placeholder, url.PathEscape(toString(val)))
		case domain.ParamQuery:
			for _, s := range toStringSlice(val) {
				query.Add(name, s)
			}
		case domain.ParamHeader:
			headerArgs[name] = toString(val)
		case domain.ParamBody:
			if name == "body" {
				// Non-object body passed through verbatim.
				if b, mErr := json.Marshal(val); mErr == nil {
					body = b
				}
			} else {
				bodyObj[name] = val
			}
		}
	}

	if len(body) == 0 && len(bodyObj) > 0 {
		if body, err = json.Marshal(bodyObj); err != nil {
			return "", nil, nil, fmt.Errorf("mcp: marshal body: %w", err)
		}
	}

	u := base + path
	if encoded := query.Encode(); encoded != "" {
		if strings.Contains(u, "?") {
			u += "&" + encoded
		} else {
			u += "?" + encoded
		}
	}
	return u, body, headerArgs, nil
}

// graphqlDocument extracts the GraphQL operation document from a tool's request
// template, reporting false for REST tools (empty/!graphql template).
func graphqlDocument(tmpl json.RawMessage) (string, bool) {
	if len(tmpl) == 0 {
		return "", false
	}
	var t struct {
		Kind     string `json:"kind"`
		Document string `json:"document"`
	}
	if err := json.Unmarshal(tmpl, &t); err != nil {
		return "", false
	}
	if t.Kind == "graphql" && t.Document != "" {
		return t.Document, true
	}
	return "", false
}

// orEmptyObject ensures GraphQL "variables" is an object, never null.
func orEmptyObject(args map[string]any) map[string]any {
	if args == nil {
		return map[string]any{}
	}
	return args
}

func toString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		// Render integers without a trailing ".0".
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%v", t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", t)
	}
}

func toStringSlice(v any) []string {
	if arr, ok := v.([]any); ok {
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			out = append(out, toString(item))
		}
		return out
	}
	return []string{toString(v)}
}

// sensitiveHeaders are never echoed back in request traces.
var sensitiveHeaders = map[string]bool{
	"authorization":       true,
	"proxy-authorization": true,
	"cookie":              true,
}

func redactHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, v := range h {
		if sensitiveHeaders[strings.ToLower(k)] {
			out[k] = "***redacted***"
			continue
		}
		out[k] = strings.Join(v, ", ")
	}
	return out
}

func flattenHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, v := range h {
		out[k] = strings.Join(v, ", ")
	}
	return out
}
