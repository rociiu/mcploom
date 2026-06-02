// Package openapi parses OpenAPI 3.x and Swagger 2.0 documents (JSON or YAML)
// and generates Conduit tool blueprints from their operations.
//
// It deliberately uses a single, dependency-light, map-based representation for
// both spec versions: the document is decoded into generic maps, internal
// $refs are resolved by JSON pointer, and operations are normalized into the
// version-agnostic connector.ToolBlueprint shape. This keeps the parser fully
// testable offline and avoids coupling Conduit to a specific spec library.
package openapi

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/conduithq/conduit/internal/connector"
	"github.com/conduithq/conduit/internal/domain"
	"sigs.k8s.io/yaml"
)

// Parser implements connector.Parser for REST APIs.
type Parser struct{}

// New returns a REST/OpenAPI parser.
func New() *Parser { return &Parser{} }

// SourceType reports that this parser handles REST sources.
func (*Parser) SourceType() domain.SourceType { return domain.SourceREST }

var httpMethods = []string{"get", "post", "put", "patch", "delete", "head", "options"}

// document is the decoded spec plus everything the resolver needs.
type document struct {
	root    map[string]any
	isV2    bool
	maxRefs int
}

// Parse decodes a spec and produces tool blueprints. It accepts JSON or YAML.
func (*Parser) Parse(_ context.Context, raw []byte) (*connector.Spec, error) {
	// sigs.k8s.io/yaml converts YAML to JSON first, so this handles both
	// formats and yields string-keyed maps compatible with encoding/json.
	jsonBytes, err := yaml.YAMLToJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("openapi: decode document: %w", err)
	}
	var root map[string]any
	if err := json.Unmarshal(jsonBytes, &root); err != nil {
		return nil, fmt.Errorf("openapi: document is not an object: %w", err)
	}

	doc := &document{root: root, maxRefs: 200}
	switch {
	case strVal(root["openapi"]) != "":
		doc.isV2 = false
	case strings.HasPrefix(strVal(root["swagger"]), "2"):
		doc.isV2 = true
	default:
		return nil, fmt.Errorf("openapi: unrecognized spec: missing 'openapi' (3.x) or 'swagger' (2.0) field")
	}

	spec := &connector.Spec{
		Title:   strVal(dig(root, "info", "title")),
		Version: strVal(dig(root, "info", "version")),
		BaseURL: doc.baseURL(),
	}

	paths, _ := root["paths"].(map[string]any)
	if len(paths) == 0 {
		return nil, fmt.Errorf("openapi: spec contains no paths")
	}

	// Deterministic ordering: sort paths so tool generation is reproducible.
	pathKeys := sortedKeys(paths)
	seen := map[string]int{}
	for _, path := range pathKeys {
		item, ok := paths[path].(map[string]any)
		if !ok {
			continue
		}
		// Path-level parameters apply to every operation under the path.
		sharedParams, _ := item["parameters"].([]any)
		for _, method := range httpMethods {
			opRaw, ok := item[method]
			if !ok {
				continue
			}
			op, ok := opRaw.(map[string]any)
			if !ok {
				continue
			}
			bp := doc.buildTool(method, path, op, sharedParams, seen)
			spec.Tools = append(spec.Tools, bp)
		}
	}

	if len(spec.Tools) == 0 {
		return nil, fmt.Errorf("openapi: no operations found in spec")
	}
	return spec, nil
}

// buildTool converts a single operation into a ToolBlueprint.
func (d *document) buildTool(method, path string, op map[string]any, sharedParams []any, seen map[string]int) connector.ToolBlueprint {
	name := uniqueName(toolName(method, path), seen)
	desc := describe(method, path,
		strVal(op["summary"]), strVal(op["description"]))

	properties := map[string]any{}
	required := []string{}
	locations := map[string]domain.ParamLocation{}

	// Merge path-level and operation-level parameters (operation wins on name).
	params := append([]any{}, sharedParams...)
	if opParams, ok := op["parameters"].([]any); ok {
		params = append(params, opParams...)
	}
	d.collectParams(params, properties, &required, locations)

	// Request body. OpenAPI 3.x uses requestBody.content; Swagger 2.0 models
	// the body as a parameter with in=body (handled in collectParams).
	if !d.isV2 {
		if rb, ok := op["requestBody"].(map[string]any); ok {
			d.collectRequestBody(rb, properties, &required, locations)
		}
	}

	input := map[string]any{
		"type":       "object",
		"properties": properties,
	}
	if len(required) > 0 {
		sort.Strings(required)
		input["required"] = required
	}
	inputSchema, _ := json.Marshal(input)

	var outputSchema json.RawMessage
	if out := d.responseSchema(op); out != nil {
		if b, err := json.Marshal(out); err == nil {
			outputSchema = b
		}
	}

	return connector.ToolBlueprint{
		Name:           name,
		Description:    desc,
		Method:         domain.HTTPMethod(strings.ToUpper(method)),
		PathTemplate:   path,
		InputSchema:    inputSchema,
		OutputSchema:   outputSchema,
		ParamLocations: locations,
	}
}

// collectParams folds path/query/header/body parameters into the input schema.
func (d *document) collectParams(params []any, properties map[string]any, required *[]string, locations map[string]domain.ParamLocation) {
	for _, raw := range params {
		p, ok := d.resolve(raw).(map[string]any)
		if !ok {
			continue
		}
		name := strVal(p["name"])
		in := strVal(p["in"])
		if name == "" || in == "cookie" {
			continue
		}

		var loc domain.ParamLocation
		var schema any
		switch in {
		case "path":
			loc = domain.ParamPath
			schema = d.paramSchema(p)
		case "query":
			loc = domain.ParamQuery
			schema = d.paramSchema(p)
		case "header":
			loc = domain.ParamHeader
			schema = d.paramSchema(p)
		case "body": // Swagger 2.0 body parameter
			if s, ok := d.resolve(p["schema"]).(map[string]any); ok {
				d.mergeObjectInto(s, properties, required, locations, domain.ParamBody)
			}
			continue
		case "formData": // Swagger 2.0 form fields
			loc = domain.ParamBody
			schema = d.paramSchema(p)
		default:
			continue
		}

		properties[name] = withDescription(schema, strVal(p["description"]))
		locations[name] = loc
		if b, _ := p["required"].(bool); b {
			*required = append(*required, name)
		}
	}
}

// collectRequestBody folds an OpenAPI 3.x request body (application/json) into
// the input schema, flattening its top-level object properties.
func (d *document) collectRequestBody(rb map[string]any, properties map[string]any, required *[]string, locations map[string]domain.ParamLocation) {
	content, _ := rb["content"].(map[string]any)
	media := pickJSONMedia(content)
	if media == nil {
		return
	}
	schema, ok := d.resolve(media["schema"]).(map[string]any)
	if !ok {
		return
	}
	bodyRequired, _ := rb["required"].(bool)
	if strVal(schema["type"]) == "object" || schema["properties"] != nil {
		d.mergeObjectInto(schema, properties, required, locations, domain.ParamBody)
		return
	}
	// Non-object body (array/scalar): expose under a single "body" property.
	properties["body"] = schema
	locations["body"] = domain.ParamBody
	if bodyRequired {
		*required = append(*required, "body")
	}
}

// mergeObjectInto flattens an object schema's properties into the tool input.
func (d *document) mergeObjectInto(schema, properties map[string]any, required *[]string, locations map[string]domain.ParamLocation, loc domain.ParamLocation) {
	props, _ := schema["properties"].(map[string]any)
	for name, ps := range props {
		properties[name] = d.resolve(ps)
		locations[name] = loc
	}
	if req, ok := schema["required"].([]any); ok {
		for _, r := range req {
			if s := strVal(r); s != "" {
				*required = append(*required, s)
			}
		}
	}
}

// paramSchema returns the JSON Schema for a parameter, handling both the
// OpenAPI 3.x form (param.schema) and the Swagger 2.0 inline form
// (param.type/format/items/enum).
func (d *document) paramSchema(p map[string]any) any {
	if s, ok := d.resolve(p["schema"]).(map[string]any); ok {
		return s
	}
	schema := map[string]any{}
	for _, k := range []string{"type", "format", "enum", "items", "default", "minimum", "maximum"} {
		if v, ok := p[k]; ok {
			schema[k] = d.resolve(v)
		}
	}
	if schema["type"] == nil {
		schema["type"] = "string"
	}
	return schema
}

// responseSchema returns the JSON schema of the preferred success response.
func (d *document) responseSchema(op map[string]any) any {
	responses, ok := op["responses"].(map[string]any)
	if !ok {
		return nil
	}
	for _, code := range []string{"200", "201", "2XX", "default"} {
		resp, ok := d.resolve(responses[code]).(map[string]any)
		if !ok {
			continue
		}
		if d.isV2 {
			if s := d.resolve(resp["schema"]); s != nil {
				return s
			}
			continue
		}
		content, _ := resp["content"].(map[string]any)
		if media := pickJSONMedia(content); media != nil {
			if s := d.resolve(media["schema"]); s != nil {
				return s
			}
		}
	}
	return nil
}

// baseURL derives the upstream base URL from the spec, version-aware.
func (d *document) baseURL() string {
	if d.isV2 {
		host := strVal(d.root["host"])
		base := strVal(d.root["basePath"])
		scheme := "https"
		if schemes, ok := d.root["schemes"].([]any); ok && len(schemes) > 0 {
			if s := strVal(schemes[0]); s != "" {
				scheme = s
			}
		}
		if host == "" {
			return base
		}
		return scheme + "://" + host + base
	}
	if servers, ok := d.root["servers"].([]any); ok && len(servers) > 0 {
		if s, ok := servers[0].(map[string]any); ok {
			return strVal(s["url"])
		}
	}
	return ""
}

// resolve follows a single-level $ref (recursively) within the document. It
// guards against runaway/cyclic refs via maxRefs. Non-ref values pass through.
func (d *document) resolve(v any) any {
	for i := 0; i < d.maxRefs; i++ {
		m, ok := v.(map[string]any)
		if !ok {
			return v
		}
		ref, ok := m["$ref"].(string)
		if !ok {
			return v
		}
		target := d.lookupRef(ref)
		if target == nil {
			return map[string]any{} // dangling ref -> empty schema
		}
		v = target
	}
	return v
}

// lookupRef resolves a local JSON pointer like "#/components/schemas/Pet" or
// "#/definitions/Pet". External refs are not supported.
func (d *document) lookupRef(ref string) any {
	if !strings.HasPrefix(ref, "#/") {
		return nil
	}
	cur := any(d.root)
	for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur, ok = m[part]
		if !ok {
			return nil
		}
	}
	return cur
}

// --- small helpers ---------------------------------------------------------

func strVal(v any) string {
	s, _ := v.(string)
	return s
}

func dig(m map[string]any, keys ...string) any {
	cur := any(m)
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[k]
	}
	return cur
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// pickJSONMedia selects a JSON-ish media type from a content map, preferring
// application/json and tolerating vendor (+json) suffixes.
func pickJSONMedia(content map[string]any) map[string]any {
	if content == nil {
		return nil
	}
	if m, ok := content["application/json"].(map[string]any); ok {
		return m
	}
	for ct, m := range content {
		if strings.Contains(ct, "json") {
			if mm, ok := m.(map[string]any); ok {
				return mm
			}
		}
	}
	return nil
}

// withDescription returns the schema with a description attached when the
// schema is an object and a description is available and not already present.
func withDescription(schema any, desc string) any {
	if desc == "" {
		return schema
	}
	m, ok := schema.(map[string]any)
	if !ok {
		return schema
	}
	if _, exists := m["description"]; !exists {
		m["description"] = desc
	}
	return m
}
