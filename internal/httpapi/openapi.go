package httpapi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/FinancyOrg/backend/internal/auth"
)

// openAPIInfoVersion is the OpenAPI document version. It stays independent of
// VERSION so the repo's automatic patch bump does not stale the committed spec.
const openAPIInfoVersion = "1.0.0"

//go:generate env UPDATE_OPENAPI=1 go test -count=1 -timeout 60s -run ^TestOpenAPISpecMatchesRoutes$

const committedOpenAPIRel = "docs/openapi.json"

var openAPIPathParamRe = regexp.MustCompile(`\{([^{}]+)\}`)

// OpenAPI document types. encoding/json emits struct fields in declaration
// order and map keys in sorted order, so the committed file is stable.
type openAPIDoc struct {
	OpenAPI    string                     `json:"openapi"`
	Info       openAPIInfo                `json:"info"`
	Tags       []openAPITag               `json:"tags,omitempty"`
	Paths      map[string]openAPIPathItem `json:"paths"`
	Components openAPIComponents          `json:"components"`
	Security   []map[string][]string      `json:"security"`
}

type openAPIInfo struct {
	Title       string `json:"title"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

type openAPITag struct {
	Name string `json:"name"`
}

type openAPIPathItem map[string]openAPIOperation

type openAPIOperation struct {
	Tags        []string               `json:"tags,omitempty"`
	Summary     string                 `json:"summary"`
	OperationID string                 `json:"operationId"`
	Parameters  []openAPIParameter     `json:"parameters,omitempty"`
	Responses   map[string]openAPIResp `json:"responses"`
	Security    *[]map[string][]string `json:"security,omitempty"`
}

type openAPIParameter struct {
	Name     string        `json:"name"`
	In       string        `json:"in"`
	Required bool          `json:"required"`
	Schema   openAPISchema `json:"schema"`
}

type openAPISchema struct {
	Type string `json:"type"`
}

type openAPIResp struct {
	Description string `json:"description"`
}

type openAPIComponents struct {
	SecuritySchemes map[string]openAPISecurityScheme `json:"securitySchemes"`
}

type openAPISecurityScheme struct {
	Type        string `json:"type"`
	In          string `json:"in"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func marshalOpenAPI(routes []route) ([]byte, error) {
	doc, err := buildOpenAPI(routes)
	if err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func buildOpenAPI(routes []route) (*openAPIDoc, error) {
	if len(routes) == 0 {
		return nil, fmt.Errorf("openapi: route table is empty")
	}

	paths := make(map[string]openAPIPathItem, len(routes))
	tagSeen := map[string]bool{}
	var tags []openAPITag
	opIDs := map[string]string{}

	for _, rt := range routes {
		method := strings.ToUpper(strings.TrimSpace(rt.method))
		pattern := strings.TrimSpace(rt.pattern)
		if method == "" || pattern == "" {
			return nil, fmt.Errorf("openapi: route is missing method or path")
		}
		if !strings.HasPrefix(pattern, "/") {
			return nil, fmt.Errorf("openapi: path %q must start with /", pattern)
		}
		if rt.public && strings.Contains(pattern, "{") {
			return nil, fmt.Errorf("openapi: public route %s %s must be an exact path", method, pattern)
		}

		item, ok := paths[pattern]
		if !ok {
			item = openAPIPathItem{}
			paths[pattern] = item
		}
		key := strings.ToLower(method)
		if _, exists := item[key]; exists {
			return nil, fmt.Errorf("openapi: duplicate operation %s %s", method, pattern)
		}

		params, err := openAPIPathParameters(pattern)
		if err != nil {
			return nil, fmt.Errorf("openapi: %s %s: %w", method, pattern, err)
		}

		opID := openAPIOperationID(method, pattern)
		if prev, exists := opIDs[opID]; exists {
			return nil, fmt.Errorf("openapi: operationId %q collides (%s and %s %s)", opID, prev, method, pattern)
		}
		opIDs[opID] = method + " " + pattern

		tag := openAPITagName(pattern)
		if !tagSeen[tag] {
			tagSeen[tag] = true
			tags = append(tags, openAPITag{Name: tag})
		}

		op := openAPIOperation{
			Tags:        []string{tag},
			Summary:     method + " " + pattern,
			OperationID: opID,
			Parameters:  params,
			Responses: map[string]openAPIResp{
				"default": {
					Description: "Handler response. Request bodies, query parameters, and response schemas are omitted; handlers do not declare typed contracts.",
				},
			},
		}
		if rt.public {
			empty := []map[string][]string{}
			op.Security = &empty
		} else {
			req := []map[string][]string{{"sessionCookie": {}}}
			op.Security = &req
		}
		item[key] = op
	}

	return &openAPIDoc{
		OpenAPI: "3.0.3",
		Info: openAPIInfo{
			Title:   "Financy HTTP API",
			Version: openAPIInfoVersion,
			Description: "Path-only OpenAPI 3 document generated from (*httpapi.Server).routes() in internal/httpapi/server.go. " +
				"Each registered method and path template is one operation. Path parameters come from {name} segments. " +
				"Public routes declare security: []; every other route requires the " + auth.SessionCookieName + " session cookie. " +
				"The process version is reported by GET /api/health, not by this document. " +
				"Request bodies, query parameters, response schemas, status codes, implicit HEAD, 405 Allow, and middleware-only outcomes (401, 429) are omitted. " +
				"POST /api/auth/dev is registered and returns 404 unless local DEV_LOGIN is set. POST /api/exchanges is registered and always returns 410. " +
				"Regenerate with go generate ./internal/httpapi (see docs/technical/12-http-api.md).",
		},
		Tags:  tags,
		Paths: paths,
		Components: openAPIComponents{
			SecuritySchemes: map[string]openAPISecurityScheme{
				"sessionCookie": {
					Type:        "apiKey",
					In:          "cookie",
					Name:        auth.SessionCookieName,
					Description: "HMAC session cookie issued by POST /api/auth/google or, locally, POST /api/auth/dev.",
				},
			},
		},
		Security: []map[string][]string{{"sessionCookie": {}}},
	}, nil
}

func openAPIPathParameters(pattern string) ([]openAPIParameter, error) {
	matches := openAPIPathParamRe.FindAllStringSubmatch(pattern, -1)
	if len(matches) == 0 {
		if strings.ContainsAny(pattern, "{}") {
			return nil, fmt.Errorf("malformed path parameter in %q", pattern)
		}
		return nil, nil
	}
	seen := map[string]bool{}
	out := make([]openAPIParameter, 0, len(matches))
	for _, m := range matches {
		name := m[1]
		if name == "" || strings.ContainsAny(name, "/ ") {
			return nil, fmt.Errorf("invalid path parameter %q", m[0])
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate path parameter %q", name)
		}
		seen[name] = true
		out = append(out, openAPIParameter{
			Name:     name,
			In:       "path",
			Required: true,
			Schema:   openAPISchema{Type: "string"},
		})
	}
	stripped := openAPIPathParamRe.ReplaceAllString(pattern, "")
	if strings.ContainsAny(stripped, "{}") {
		return nil, fmt.Errorf("malformed path parameter in %q", pattern)
	}
	return out, nil
}

func openAPIOperationID(method, pattern string) string {
	var b strings.Builder
	b.WriteString(strings.ToLower(method))
	for _, r := range pattern {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			continue
		}
		if b.Len() > 0 && b.String()[b.Len()-1] != '_' {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

func openAPITagName(pattern string) string {
	rest := strings.TrimPrefix(pattern, "/")
	parts := strings.Split(rest, "/")
	if len(parts) >= 2 && parts[0] == "api" {
		if parts[1] == "v1" && len(parts) >= 3 && parts[2] != "" && !strings.HasPrefix(parts[2], "{") {
			return "v1/" + parts[2]
		}
		if parts[1] != "" && !strings.HasPrefix(parts[1], "{") {
			return parts[1]
		}
	}
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return "api"
}

func committedOpenAPIPath() (string, error) {
	root, err := moduleRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, committedOpenAPIRel), nil
}

func writeCommittedOpenAPI(routes []route) error {
	raw, err := marshalOpenAPI(routes)
	if err != nil {
		return err
	}
	path, err := committedOpenAPIPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("openapi: go.mod not found from %s", dir)
		}
		dir = parent
	}
}
