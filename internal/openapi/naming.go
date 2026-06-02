package openapi

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/conduithq/conduit/internal/domain"
)

// methodPrefix maps an HTTP verb to the tool-name prefix per Conduit's naming
// rules:
//
//	GET    -> get_
//	POST   -> create_
//	PUT    -> update_
//	PATCH  -> patch_
//	DELETE -> delete_
func methodPrefix(method string) string {
	switch strings.ToUpper(method) {
	case "GET":
		return "get"
	case "POST":
		return "create"
	case "PUT":
		return "update"
	case "PATCH":
		return "patch"
	case "DELETE":
		return "delete"
	default:
		return strings.ToLower(method)
	}
}

var (
	nonAlnum    = regexp.MustCompile(`[^a-zA-Z0-9]+`)
	camelBound  = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	multiUnder  = regexp.MustCompile(`_+`)
	pathParamRe = regexp.MustCompile(`\{([^}]+)\}`)
)

// snake converts an arbitrary identifier to lower_snake_case.
func snake(s string) string {
	s = camelBound.ReplaceAllString(s, "${1}_${2}")
	s = nonAlnum.ReplaceAllString(s, "_")
	s = multiUnder.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	return strings.ToLower(s)
}

// toolName derives a stable, human-friendly tool name from an HTTP method and
// path template, following Conduit's naming rules. Examples:
//
//	GET    /users          -> get_users
//	GET    /users/{id}     -> get_users_by_id
//	POST   /users          -> create_users
//	DELETE /orders/{id}    -> delete_orders_by_id
//	GET    /org/{org}/repos -> get_org_repos_by_org
func toolName(method, path string) string {
	prefix := methodPrefix(method)

	var resourceParts, paramParts []string
	for _, seg := range strings.Split(path, "/") {
		if seg == "" {
			continue
		}
		if m := pathParamRe.FindStringSubmatch(seg); m != nil {
			paramParts = append(paramParts, snake(m[1]))
			continue
		}
		resourceParts = append(resourceParts, snake(seg))
	}

	name := prefix
	if len(resourceParts) > 0 {
		name += "_" + strings.Join(resourceParts, "_")
	}
	if len(paramParts) > 0 {
		name += "_by_" + strings.Join(paramParts, "_and_")
	}
	return multiUnder.ReplaceAllString(name, "_")
}

// uniqueName ensures generated names don't collide within one spec by suffixing
// _2, _3, ... as needed. The seen set is mutated.
func uniqueName(base string, seen map[string]int) string {
	if seen[base] == 0 {
		seen[base] = 1
		return base
	}
	seen[base]++
	return base + "_" + strconv.Itoa(seen[base])
}

// describe builds a tool description from the available metadata, falling back
// to a generated sentence when the spec provides none.
func describe(method, path, summary, description string) string {
	switch {
	case summary != "":
		return summary
	case description != "":
		return firstLine(description)
	default:
		return strings.ToUpper(method) + " " + path
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

var _ = domain.HTTPMethod("") // keep domain import meaningful across refactors
