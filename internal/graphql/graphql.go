// Package graphql implements connector.Parser for GraphQL APIs: it parses a
// GraphQL SDL schema and turns each Query/Mutation field into an MCP tool.
//
// Execution is handled by the same multi-tenant runtime as REST: each tool
// carries a request template ({"kind":"graphql","document":"..."}) that the
// executor turns into a POST of {query, variables} to the integration's base
// URL (the GraphQL endpoint). Tool arguments map directly to GraphQL variables.
//
// This is the reference implementation of the connector seam for a non-REST
// source — storage, runtime, and the dashboard required no changes.
package graphql

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mcploom/mcploom/internal/connector"
	"github.com/mcploom/mcploom/internal/domain"
	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
)

// selectionDepth bounds how deep the default selection set descends into nested
// object types when generating an operation document.
const selectionDepth = 2

// Parser implements connector.Parser for GraphQL SDL.
type Parser struct{}

// New returns a GraphQL parser.
func New() *Parser { return &Parser{} }

// SourceType reports that this parser handles GraphQL sources.
func (*Parser) SourceType() domain.SourceType { return domain.SourceGraphQL }

// Parse loads an SDL schema and generates tool blueprints for its Query and
// Mutation fields.
func (*Parser) Parse(_ context.Context, raw []byte) (*connector.Spec, error) {
	schema, err := gqlparser.LoadSchema(&ast.Source{Name: "schema.graphql", Input: string(raw)})
	if err != nil {
		return nil, fmt.Errorf("graphql: load schema: %w", err)
	}

	spec := &connector.Spec{Title: "GraphQL API"}
	seen := map[string]int{}

	for _, root := range []struct {
		op  string
		def *ast.Definition
	}{
		{"query", schema.Query},
		{"mutation", schema.Mutation},
	} {
		if root.def == nil {
			continue
		}
		// Deterministic ordering.
		fields := append(ast.FieldList{}, root.def.Fields...)
		sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
		for _, f := range fields {
			if strings.HasPrefix(f.Name, "__") {
				continue // skip introspection meta-fields
			}
			spec.Tools = append(spec.Tools, buildTool(schema, root.op, f, seen))
		}
	}

	if len(spec.Tools) == 0 {
		return nil, fmt.Errorf("graphql: schema has no Query or Mutation fields")
	}
	return spec, nil
}

func buildTool(schema *ast.Schema, op string, f *ast.FieldDefinition, seen map[string]int) connector.ToolBlueprint {
	name := uniqueName(op+"_"+snake(f.Name), seen)
	desc := strings.TrimSpace(f.Description)
	if desc == "" {
		desc = fmt.Sprintf("GraphQL %s %s", op, f.Name)
	}

	properties := map[string]any{}
	required := []string{}
	locations := map[string]domain.ParamLocation{}
	for _, arg := range f.Arguments {
		properties[arg.Name] = typeToSchema(schema, arg.Type, 0)
		locations[arg.Name] = domain.ParamBody
		if arg.Type.NonNull {
			required = append(required, arg.Name)
		}
	}
	input := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		sort.Strings(required)
		input["required"] = required
	}
	inputSchema, _ := json.Marshal(input)

	tmpl, _ := json.Marshal(map[string]string{
		"kind":     "graphql",
		"document": buildDocument(schema, op, f),
	})

	return connector.ToolBlueprint{
		Name:            name,
		Description:     desc,
		Method:          "POST",
		PathTemplate:    "",
		InputSchema:     inputSchema,
		ParamLocations:  locations,
		RequestTemplate: tmpl,
	}
}

// buildDocument renders an executable operation, e.g.
//
//	query ($id: ID!) { user(id: $id) { id name } }
func buildDocument(schema *ast.Schema, op string, f *ast.FieldDefinition) string {
	var varDefs, callArgs []string
	for _, a := range f.Arguments {
		varDefs = append(varDefs, "$"+a.Name+": "+renderType(a.Type))
		callArgs = append(callArgs, a.Name+": $"+a.Name)
	}

	var b strings.Builder
	b.WriteString(op)
	if len(varDefs) > 0 {
		b.WriteString(" (" + strings.Join(varDefs, ", ") + ")")
	}
	b.WriteString(" { ")
	b.WriteString(f.Name)
	if len(callArgs) > 0 {
		b.WriteString("(" + strings.Join(callArgs, ", ") + ")")
	}
	if sel := buildSelection(schema, coreType(f.Type), selectionDepth, map[string]bool{}); sel != "" {
		b.WriteString(" " + sel)
	}
	b.WriteString(" }")
	return b.String()
}

// buildSelection returns a selection set (with braces) for an object/interface
// return type, or "" for leaf (scalar/enum) types. It bounds depth and guards
// against recursive types, falling back to `{ __typename }` so the query is
// always valid.
func buildSelection(schema *ast.Schema, typeName string, depth int, visited map[string]bool) string {
	def := schema.Types[typeName]
	if def == nil || def.Kind == ast.Scalar || def.Kind == ast.Enum {
		return ""
	}
	if def.Kind == ast.Union || depth <= 0 || visited[typeName] {
		return "{ __typename }"
	}
	visited[typeName] = true
	defer delete(visited, typeName)

	var fields []string
	for _, f := range def.Fields {
		if strings.HasPrefix(f.Name, "__") || len(f.Arguments) > 0 {
			continue // skip meta fields and fields that require arguments
		}
		sub := buildSelection(schema, coreType(f.Type), depth-1, visited)
		if sub == "" {
			fields = append(fields, f.Name)
		} else {
			fields = append(fields, f.Name+" "+sub)
		}
	}
	if len(fields) == 0 {
		return "{ __typename }"
	}
	return "{ " + strings.Join(fields, " ") + " }"
}

// renderType renders a GraphQL type reference, e.g. [Int!]!.
func renderType(t *ast.Type) string {
	if t.Elem != nil {
		s := "[" + renderType(t.Elem) + "]"
		if t.NonNull {
			s += "!"
		}
		return s
	}
	s := t.NamedType
	if t.NonNull {
		s += "!"
	}
	return s
}

// coreType unwraps list wrappers to the underlying named type.
func coreType(t *ast.Type) string {
	for t.Elem != nil {
		t = t.Elem
	}
	return t.NamedType
}

// typeToSchema maps a GraphQL type to a JSON Schema fragment.
func typeToSchema(schema *ast.Schema, t *ast.Type, depth int) map[string]any {
	if t.Elem != nil {
		return map[string]any{"type": "array", "items": typeToSchema(schema, t.Elem, depth)}
	}
	switch t.NamedType {
	case "Int":
		return map[string]any{"type": "integer"}
	case "Float":
		return map[string]any{"type": "number"}
	case "Boolean":
		return map[string]any{"type": "boolean"}
	case "String", "ID":
		return map[string]any{"type": "string"}
	}
	def := schema.Types[t.NamedType]
	if def == nil {
		return map[string]any{"type": "string"}
	}
	switch def.Kind {
	case ast.Enum:
		vals := make([]string, 0, len(def.EnumValues))
		for _, v := range def.EnumValues {
			vals = append(vals, v.Name)
		}
		return map[string]any{"type": "string", "enum": vals}
	case ast.InputObject:
		// Expand one level of input-object fields; deeper nesting is summarized.
		props := map[string]any{}
		if depth < 1 {
			for _, fld := range def.Fields {
				props[fld.Name] = typeToSchema(schema, fld.Type, depth+1)
			}
		}
		return map[string]any{"type": "object", "properties": props}
	default:
		return map[string]any{"type": "string"}
	}
}

// --- naming helpers --------------------------------------------------------

var (
	camelBound = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	nonAlnum   = regexp.MustCompile(`[^a-zA-Z0-9]+`)
	multiUnder = regexp.MustCompile(`_+`)
)

func snake(s string) string {
	s = camelBound.ReplaceAllString(s, "${1}_${2}")
	s = nonAlnum.ReplaceAllString(s, "_")
	s = multiUnder.ReplaceAllString(s, "_")
	return strings.ToLower(strings.Trim(s, "_"))
}

func uniqueName(base string, seen map[string]int) string {
	if seen[base] == 0 {
		seen[base] = 1
		return base
	}
	seen[base]++
	return fmt.Sprintf("%s_%d", base, seen[base])
}
