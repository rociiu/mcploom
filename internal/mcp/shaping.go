package mcp

import (
	"encoding/json"
	"strings"

	"github.com/mcploom/mcploom/internal/domain"
)

const maxBodyBytes = 512 << 10

type shaping struct {
	maxTokens int
	jsonPath  string
	stripKeys []string
}

func parseShaping(rs *domain.ResponseShape) shaping {
	if rs == nil {
		return shaping{}
	}
	return shaping{
		maxTokens: rs.MaxTokens,
		jsonPath:  rs.JSONPath,
		stripKeys: rs.StripFields,
	}
}

func applyShaping(body []byte, sh shaping) []byte {
	if sh.maxTokens == 0 && sh.jsonPath == "" && len(sh.stripKeys) == 0 {
		return body
	}

	var doc any
	if err := json.Unmarshal(body, &doc); err != nil {
		return body
	}

	if sh.jsonPath != "" {
		doc = applyJSONPath(doc, sh.jsonPath)
	}

	if len(sh.stripKeys) > 0 {
		doc = stripKeys(doc, sh.stripKeys)
	}

	if sh.maxTokens > 0 {
		doc = truncateTokens(doc, sh.maxTokens)
	}

	out, _ := json.Marshal(doc)
	if len(out) > maxBodyBytes {
		return body[:maxBodyBytes]
	}
	return out
}

func applyJSONPath(doc any, path string) any {
	segments := strings.Split(strings.TrimPrefix(path, "$."), ".")
	for _, seg := range segments {
		if seg == "" {
			continue
		}
		doc = traverse(doc, seg)
		if doc == nil {
			return nil
		}
	}
	return doc
}

func traverse(doc any, key string) any {
	switch d := doc.(type) {
	case map[string]any:
		return d[key]
	case []any:
		i := 0
		for idx, item := range d {
			if idx == i {
				i++
				if itemMap, ok := item.(map[string]any); ok {
					if v, ok := itemMap[key]; ok {
						return v
					}
				}
			}
		}
		return nil
	}
	return nil
}

func stripKeys(doc any, keys []string) any {
	switch d := doc.(type) {
	case map[string]any:
		for _, k := range keys {
			delete(d, k)
		}
		for k, v := range d {
			d[k] = stripKeys(v, keys)
		}
	}
	return doc
}

func truncateTokens(doc any, maxTokens int) any {
	s := jsonMarshalString(doc)
	if len(s) <= maxTokens*4 {
		return doc
	}
	return truncateRecurse(doc, maxTokens*4)
}

func truncateRecurse(doc any, limit int) any {
	switch d := doc.(type) {
	case []any:
		result := []any{}
		for _, item := range d {
			s := jsonMarshalString(result) + jsonMarshalString(item)
			if len(s) > limit {
				break
			}
			result = append(result, truncateRecurse(item, limit-len(jsonMarshalString(result))))
		}
		return result
	case map[string]any:
		result := map[string]any{}
		for k, v := range d {
			s := jsonMarshalString(result) + jsonMarshalString(v)
			if len(s) > limit {
				continue
			}
			result[k] = truncateRecurse(v, limit-len(jsonMarshalString(result)))
		}
		return result
	}
	return doc
}

func jsonMarshalString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
