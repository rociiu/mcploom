package store

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/mcploom/mcploom/internal/connector"
	"github.com/mcploom/mcploom/internal/domain"
)

func TestDiffSpec(t *testing.T) {
	current := []domain.Tool{
		{Name: "get_users", Method: "GET", PathTemplate: "/users", Description: "list", InputSchema: json.RawMessage(`{"type":"object"}`)},
		{Name: "get_user", Method: "GET", PathTemplate: "/users/{id}", Description: "one", InputSchema: json.RawMessage(`{"type":"object"}`)},
		{Name: "delete_user", Method: "DELETE", PathTemplate: "/users/{id}", Description: "rm"},
	}
	spec := &connector.Spec{Tools: []connector.ToolBlueprint{
		// unchanged
		{Name: "get_users", Method: "GET", PathTemplate: "/users", Description: "list", InputSchema: json.RawMessage(`{"type":"object"}`)},
		// changed: description + path
		{Name: "get_user", Method: "GET", PathTemplate: "/users/{userId}", Description: "fetch one", InputSchema: json.RawMessage(`{"type":"object"}`)},
		// added
		{Name: "create_user", Method: "POST", PathTemplate: "/users"},
		// delete_user removed
	}}

	diff := diffSpec(current, spec)

	if len(diff.Added) != 1 || diff.Added[0] != "create_user" {
		t.Errorf("added = %v, want [create_user]", diff.Added)
	}
	if len(diff.Removed) != 1 || diff.Removed[0] != "delete_user" {
		t.Errorf("removed = %v, want [delete_user]", diff.Removed)
	}
	if len(diff.Changed) != 1 || diff.Changed[0].Name != "get_user" {
		t.Fatalf("changed = %v, want [get_user]", diff.Changed)
	}
	if got := diff.Changed[0].Changes; !slices.Contains(got, "path") || !slices.Contains(got, "description") {
		t.Errorf("get_user changes = %v, want path+description", got)
	}
	if diff.Unchanged != 1 {
		t.Errorf("unchanged = %d, want 1", diff.Unchanged)
	}
	if !diff.HasChanges() {
		t.Error("HasChanges() = false, want true")
	}
}

func TestDiffSpecNoChanges(t *testing.T) {
	current := []domain.Tool{{Name: "a", Method: "GET", PathTemplate: "/a"}}
	spec := &connector.Spec{Tools: []connector.ToolBlueprint{{Name: "a", Method: "GET", PathTemplate: "/a"}}}
	diff := diffSpec(current, spec)
	if diff.HasChanges() {
		t.Errorf("expected no changes, got %+v", diff)
	}
	if diff.Unchanged != 1 {
		t.Errorf("unchanged = %d, want 1", diff.Unchanged)
	}
}

func TestJSONEqual(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{`{"a":1,"b":2}`, `{"b":2,"a":1}`, true}, // key order
		{`{"a":1}`, `{"a":2}`, false},
		{``, `{"type":"object","properties":{}}`, true}, // empty == canonical empty
		{`{"x": 1}`, `{"x":1}`, true},                   // whitespace
	}
	for _, c := range cases {
		if got := jsonEqual(json.RawMessage(c.a), json.RawMessage(c.b)); got != c.want {
			t.Errorf("jsonEqual(%q,%q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
