package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/mcploom/mcploom/internal/connector"
	"github.com/mcploom/mcploom/internal/domain"
)

// SpecToolChange describes how an existing tool differs from its incoming
// blueprint of the same name.
type SpecToolChange struct {
	Name    string   `json:"name"`
	Changes []string `json:"changes"` // e.g. ["method", "path", "description", "input_schema"]
}

// SpecDiff is the result of comparing a freshly parsed spec against the tools an
// integration currently has. It powers drift detection and review-before-publish.
type SpecDiff struct {
	Added     []string         `json:"added"`     // tool names new in the incoming spec
	Removed   []string         `json:"removed"`   // current tool names absent from the spec
	Changed   []SpecToolChange `json:"changed"`   // tools whose definition changed
	Unchanged int              `json:"unchanged"` // count of identical tools
}

// HasChanges reports whether the diff represents any drift.
func (d SpecDiff) HasChanges() bool {
	return len(d.Added) > 0 || len(d.Removed) > 0 || len(d.Changed) > 0
}

// toolsByIntegration returns all tools belonging to one integration (unpaged),
// scoped to the workspace.
func (s *Store) toolsByIntegration(ctx context.Context, workspaceID, integrationID uuid.UUID) ([]domain.Tool, error) {
	return s.queryTools(ctx,
		`SELECT `+toolColumns+` FROM tools
		 WHERE workspace_id = $1 AND integration_id = $2 ORDER BY name`,
		workspaceID, integrationID)
}

// DiffSpec compares the incoming spec against the integration's current tools
// without mutating anything.
func (s *Store) DiffSpec(ctx context.Context, workspaceID, integrationID uuid.UUID, spec *connector.Spec) (SpecDiff, error) {
	if _, err := s.GetIntegration(ctx, workspaceID, integrationID); err != nil {
		return SpecDiff{}, err
	}
	current, err := s.toolsByIntegration(ctx, workspaceID, integrationID)
	if err != nil {
		return SpecDiff{}, err
	}
	return diffSpec(current, spec), nil
}

// diffSpec is the pure comparison, factored out for testability.
func diffSpec(current []domain.Tool, spec *connector.Spec) SpecDiff {
	byName := make(map[string]domain.Tool, len(current))
	for _, t := range current {
		byName[t.Name] = t
	}
	incoming := make(map[string]struct{}, len(spec.Tools))

	diff := SpecDiff{Added: []string{}, Removed: []string{}, Changed: []SpecToolChange{}}
	for _, bp := range spec.Tools {
		incoming[bp.Name] = struct{}{}
		cur, ok := byName[bp.Name]
		if !ok {
			diff.Added = append(diff.Added, bp.Name)
			continue
		}
		if changes := toolChanges(cur, bp); len(changes) > 0 {
			diff.Changed = append(diff.Changed, SpecToolChange{Name: bp.Name, Changes: changes})
		} else {
			diff.Unchanged++
		}
	}
	for _, t := range current {
		if _, ok := incoming[t.Name]; !ok {
			diff.Removed = append(diff.Removed, t.Name)
		}
	}
	return diff
}

// toolChanges lists the spec-derived fields that differ between an existing tool
// and its incoming blueprint. Curation fields (enabled/tags/etc.) are ignored —
// they belong to the user, not the spec.
func toolChanges(cur domain.Tool, bp connector.ToolBlueprint) []string {
	var changes []string
	if string(cur.Method) != string(bp.Method) {
		changes = append(changes, "method")
	}
	if cur.PathTemplate != bp.PathTemplate {
		changes = append(changes, "path")
	}
	if cur.Description != bp.Description {
		changes = append(changes, "description")
	}
	if !jsonEqual(cur.InputSchema, bp.InputSchema) {
		changes = append(changes, "input_schema")
	}
	return changes
}

// ResyncTools applies a re-parsed spec while preserving per-tool curation
// (enabled flag, tags, tool_set, response_shape, retry) for tools that still
// exist. Tools absent from the new spec are deleted; new tools are inserted.
// Returns the diff that was applied.
func (s *Store) ResyncTools(ctx context.Context, workspaceID, integrationID uuid.UUID, spec *connector.Spec) (SpecDiff, error) {
	current, err := s.toolsByIntegration(ctx, workspaceID, integrationID)
	if err != nil {
		return SpecDiff{}, err
	}
	diff := diffSpec(current, spec)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SpecDiff{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Delete tools that are gone from the spec.
	for _, name := range diff.Removed {
		if _, err := tx.Exec(ctx,
			`DELETE FROM tools WHERE workspace_id = $1 AND integration_id = $2 AND name = $3`,
			workspaceID, integrationID, name); err != nil {
			return SpecDiff{}, fmt.Errorf("store: resync delete %q: %w", name, err)
		}
	}

	existing := make(map[string]struct{}, len(current))
	for _, t := range current {
		existing[t.Name] = struct{}{}
	}

	for _, bp := range spec.Tools {
		locations, _ := json.Marshal(bp.ParamLocations)
		input := bp.InputSchema
		if len(input) == 0 {
			input = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		if _, ok := existing[bp.Name]; ok {
			// Update spec-derived fields only; leave curation untouched.
			if _, err := tx.Exec(ctx,
				`UPDATE tools SET description = $4, method = $5, path_template = $6,
				   input_schema = $7, output_schema = $8, param_locations = $9,
				   request_template = $10, updated_at = now()
				 WHERE workspace_id = $1 AND integration_id = $2 AND name = $3`,
				workspaceID, integrationID, bp.Name,
				bp.Description, string(bp.Method), bp.PathTemplate,
				string(input), nullJSON(bp.OutputSchema), string(locations), nullJSON(bp.RequestTemplate),
			); err != nil {
				return SpecDiff{}, fmt.Errorf("store: resync update %q: %w", bp.Name, err)
			}
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO tools
			   (workspace_id, integration_id, name, description, enabled, method, path_template, input_schema, output_schema, param_locations, request_template)
			 VALUES ($1, $2, $3, $4, TRUE, $5, $6, $7, $8, $9, $10)`,
			workspaceID, integrationID, bp.Name, bp.Description, string(bp.Method), bp.PathTemplate,
			string(input), nullJSON(bp.OutputSchema), string(locations), nullJSON(bp.RequestTemplate),
		); err != nil {
			return SpecDiff{}, fmt.Errorf("store: resync insert %q: %w", bp.Name, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return SpecDiff{}, err
	}
	return diff, nil
}

// jsonEqual compares two JSON documents for semantic equality, ignoring key
// order and insignificant whitespace. Empty/absent documents are treated as
// the canonical empty object schema.
func jsonEqual(a, b json.RawMessage) bool {
	na, err1 := canonicalJSON(a)
	nb, err2 := canonicalJSON(b)
	if err1 != nil || err2 != nil {
		return bytes.Equal(a, b)
	}
	return bytes.Equal(na, nb)
}

func canonicalJSON(raw json.RawMessage) ([]byte, error) {
	if len(raw) == 0 {
		return []byte(`{"properties":{},"type":"object"}`), nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	// json.Marshal sorts map keys, giving a stable canonical form.
	return json.Marshal(v)
}
