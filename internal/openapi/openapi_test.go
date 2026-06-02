package openapi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/conduithq/conduit/internal/domain"
)

const petstoreV3 = `
openapi: 3.0.3
info:
  title: Petstore
  version: 1.0.0
servers:
  - url: https://api.petstore.io/v1
paths:
  /pets:
    get:
      summary: List all pets
      parameters:
        - name: limit
          in: query
          required: false
          schema: { type: integer }
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema:
                type: array
                items: { $ref: '#/components/schemas/Pet' }
    post:
      summary: Create a pet
      requestBody:
        required: true
        content:
          application/json:
            schema: { $ref: '#/components/schemas/Pet' }
      responses:
        '201': { description: created }
  /pets/{petId}:
    get:
      summary: Get a pet
      parameters:
        - name: petId
          in: path
          required: true
          schema: { type: string }
      responses:
        '200': { description: ok }
    delete:
      summary: Remove a pet
      parameters:
        - name: petId
          in: path
          required: true
          schema: { type: string }
      responses:
        '204': { description: gone }
components:
  schemas:
    Pet:
      type: object
      required: [name]
      properties:
        id: { type: integer, format: int64 }
        name: { type: string }
        tag: { type: string }
`

type schemaView struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties"`
	Required   []string       `json:"required"`
}

func TestParseV3NamingAndBaseURL(t *testing.T) {
	res, err := New().Parse(context.Background(), []byte(petstoreV3))
	if err != nil {
		t.Fatal(err)
	}
	if res.BaseURL != "https://api.petstore.io/v1" {
		t.Fatalf("base url = %q", res.BaseURL)
	}
	if res.Title != "Petstore" {
		t.Fatalf("title = %q", res.Title)
	}

	want := map[string]domain.HTTPMethod{
		"get_pets":              "GET",
		"create_pets":           "POST",
		"get_pets_by_pet_id":    "GET",
		"delete_pets_by_pet_id": "DELETE",
	}
	got := map[string]domain.HTTPMethod{}
	for _, tl := range res.Tools {
		got[tl.Name] = tl.Method
	}
	for name, method := range want {
		if got[name] != method {
			t.Errorf("tool %q: method = %q, want %q (all: %v)", name, got[name], method, got)
		}
	}
}

func TestParseV3RequestBodyFlattened(t *testing.T) {
	res, _ := New().Parse(context.Background(), []byte(petstoreV3))
	for _, tl := range res.Tools {
		if tl.Name != "create_pets" {
			continue
		}
		var s schemaView
		_ = json.Unmarshal(tl.InputSchema, &s)
		if _, ok := s.Properties["name"]; !ok {
			t.Fatalf("expected body property 'name' flattened into input, got %v", s.Properties)
		}
		if tl.ParamLocations["name"] != domain.ParamBody {
			t.Fatalf("name location = %q, want body", tl.ParamLocations["name"])
		}
		if len(s.Required) == 0 || s.Required[0] != "name" {
			t.Fatalf("expected 'name' required, got %v", s.Required)
		}
		return
	}
	t.Fatal("create_pets tool not found")
}

func TestParseV3PathParamLocation(t *testing.T) {
	res, _ := New().Parse(context.Background(), []byte(petstoreV3))
	for _, tl := range res.Tools {
		if tl.Name == "get_pets_by_pet_id" {
			if tl.ParamLocations["petId"] != domain.ParamPath {
				t.Fatalf("petId location = %q, want path", tl.ParamLocations["petId"])
			}
			return
		}
	}
	t.Fatal("get_pets_by_pet_id not found")
}

const petstoreV2 = `
swagger: "2.0"
info:
  title: Legacy Petstore
  version: "1.0"
host: legacy.petstore.io
basePath: /api
schemes: [https]
paths:
  /pets:
    get:
      summary: List pets
      parameters:
        - name: limit
          in: query
          type: integer
      responses:
        '200':
          description: ok
          schema:
            type: array
            items: { $ref: '#/definitions/Pet' }
    post:
      summary: Add pet
      parameters:
        - name: body
          in: body
          required: true
          schema: { $ref: '#/definitions/Pet' }
      responses:
        '200': { description: ok }
definitions:
  Pet:
    type: object
    required: [name]
    properties:
      id: { type: integer }
      name: { type: string }
`

func TestParseV2(t *testing.T) {
	res, err := New().Parse(context.Background(), []byte(petstoreV2))
	if err != nil {
		t.Fatalf("parse v2: %v", err)
	}
	if res.BaseURL != "https://legacy.petstore.io/api" {
		t.Fatalf("v2 base url = %q", res.BaseURL)
	}
	var post domain.HTTPMethod
	var foundBody bool
	for _, tl := range res.Tools {
		if tl.Name == "create_pets" {
			post = tl.Method
			if tl.ParamLocations["name"] == domain.ParamBody {
				foundBody = true
			}
		}
	}
	if post != "POST" {
		t.Fatalf("create_pets method = %q", post)
	}
	if !foundBody {
		t.Fatal("expected v2 body schema flattened with body location")
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := New().Parse(context.Background(), []byte(`{"random":"json"}`)); err == nil {
		t.Fatal("expected error for non-spec document")
	}
}

func TestToolNaming(t *testing.T) {
	cases := []struct{ method, path, want string }{
		{"GET", "/users", "get_users"},
		{"GET", "/users/{id}", "get_users_by_id"},
		{"POST", "/users", "create_users"},
		{"PUT", "/users/{id}", "update_users_by_id"},
		{"PATCH", "/users/{id}", "patch_users_by_id"},
		{"DELETE", "/orders/{orderId}", "delete_orders_by_order_id"},
		{"GET", "/org/{org}/repos", "get_org_repos_by_org"},
	}
	for _, c := range cases {
		if got := toolName(c.method, c.path); got != c.want {
			t.Errorf("toolName(%s %s) = %q, want %q", c.method, c.path, got, c.want)
		}
	}
}
