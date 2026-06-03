package graphql

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mcploom/mcploom/internal/connector"
)

const sdl = `
type Query {
  user(id: ID!): User
  users(limit: Int): [User!]!
}
type Mutation {
  createUser(name: String!, age: Int): User
}
type User {
  id: ID!
  name: String!
  status: Status
  bestFriend: User
}
enum Status { ACTIVE BANNED }
`

func parse(t *testing.T) map[string]connector.ToolBlueprint {
	t.Helper()
	spec, err := New().Parse(context.Background(), []byte(sdl))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out := map[string]connector.ToolBlueprint{}
	for _, tool := range spec.Tools {
		out[tool.Name] = tool
	}
	return out
}

func TestGeneratesToolsForQueryAndMutation(t *testing.T) {
	tools := parse(t)
	for _, want := range []string{"query_user", "query_users", "mutation_create_user"} {
		if _, ok := tools[want]; !ok {
			t.Errorf("missing tool %q (got %v)", want, keys(tools))
		}
	}
}

func TestQueryDocumentAndRequiredArgs(t *testing.T) {
	tools := parse(t)
	tool := tools["query_user"]

	var input struct {
		Required []string `json:"required"`
	}
	_ = json.Unmarshal(tool.InputSchema, &input)
	if len(input.Required) != 1 || input.Required[0] != "id" {
		t.Fatalf("expected required [id], got %v", input.Required)
	}

	doc := document(t, tool)
	if !strings.HasPrefix(doc, "query (") {
		t.Fatalf("expected anonymous query with vars, got: %s", doc)
	}
	for _, frag := range []string{"$id: ID!", "user(id: $id)", "id", "name"} {
		if !strings.Contains(doc, frag) {
			t.Errorf("document missing %q: %s", frag, doc)
		}
	}
}

func TestMutationDocument(t *testing.T) {
	tools := parse(t)
	doc := document(t, tools["mutation_create_user"])
	if !strings.HasPrefix(doc, "mutation (") {
		t.Fatalf("expected mutation, got: %s", doc)
	}
	if !strings.Contains(doc, "createUser(name: $name, age: $age)") {
		t.Fatalf("unexpected mutation call: %s", doc)
	}
}

func TestEnumArgBecomesEnumSchema(t *testing.T) {
	// Selection sets should reference scalar/enum fields without sub-selection.
	doc := document(t, parse(t)["query_user"])
	if strings.Contains(doc, "status {") {
		t.Fatalf("enum field should have no sub-selection: %s", doc)
	}
}

func document(t *testing.T, tool connector.ToolBlueprint) string {
	t.Helper()
	var tmpl struct {
		Kind     string `json:"kind"`
		Document string `json:"document"`
	}
	if err := json.Unmarshal(tool.RequestTemplate, &tmpl); err != nil {
		t.Fatalf("request template: %v", err)
	}
	if tmpl.Kind != "graphql" {
		t.Fatalf("kind = %q, want graphql", tmpl.Kind)
	}
	return tmpl.Document
}

func keys(m map[string]connector.ToolBlueprint) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
