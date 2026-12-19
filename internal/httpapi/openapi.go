package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/FinancyOrg/backend/internal/auth"
)

// openAPIInfoVersion is the OpenAPI document version. It stays independent of
// VERSION so the repo's automatic patch bump does not stale the committed spec.
const openAPIInfoVersion = "1.1.0"

// OpenAPISpecPath is the public route that serves the generated document.
const OpenAPISpecPath = "/api/openapi.json"

// UnmatchedRouteMessage is returned with every unmatched-route 404 so a
// caller that guessed a URL can find the real API surface.
const UnmatchedRouteMessage = "No route matches this request. Check GET /api/openapi.json for the API surface."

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
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type openAPIPathItem map[string]openAPIOperation

type openAPIOperation struct {
	Tags        []string               `json:"tags,omitempty"`
	Summary     string                 `json:"summary"`
	Description string                 `json:"description,omitempty"`
	OperationID string                 `json:"operationId"`
	Parameters  []openAPIParameter     `json:"parameters,omitempty"`
	RequestBody *openAPIRequestBody    `json:"requestBody,omitempty"`
	Responses   map[string]openAPIResp `json:"responses"`
	Security    *[]map[string][]string `json:"security,omitempty"`
}

type openAPIParameter struct {
	Name        string        `json:"name"`
	In          string        `json:"in"`
	Description string        `json:"description,omitempty"`
	Required    bool          `json:"required"`
	Schema      openAPISchema `json:"schema"`
}

type openAPIRequestBody struct {
	Description string                      `json:"description,omitempty"`
	Required    bool                        `json:"required"`
	Content     map[string]openAPIMediaType `json:"content"`
}

type openAPIMediaType struct {
	Schema openAPISchema `json:"schema"`
}

type openAPISchema struct {
	Ref         string                   `json:"$ref,omitempty"`
	Type        string                   `json:"type,omitempty"`
	Format      string                   `json:"format,omitempty"`
	Description string                   `json:"description,omitempty"`
	Nullable    bool                     `json:"nullable,omitempty"`
	Enum        []string                 `json:"enum,omitempty"`
	Pattern     string                   `json:"pattern,omitempty"`
	MinLength   *int                     `json:"minLength,omitempty"`
	MaxLength   *int                     `json:"maxLength,omitempty"`
	Minimum     *int                     `json:"minimum,omitempty"`
	Maximum     *int                     `json:"maximum,omitempty"`
	MinItems    *int                     `json:"minItems,omitempty"`
	Default     any                      `json:"default,omitempty"`
	Properties  map[string]openAPISchema `json:"properties,omitempty"`
	Required    []string                 `json:"required,omitempty"`
	Items       *openAPISchema           `json:"items,omitempty"`
}

type openAPIResp struct {
	Description string                      `json:"description"`
	Content     map[string]openAPIMediaType `json:"content,omitempty"`
}

type openAPIComponents struct {
	Schemas         map[string]openAPISchema         `json:"schemas"`
	SecuritySchemes map[string]openAPISecurityScheme `json:"securitySchemes"`
}

type openAPISecurityScheme struct {
	Type        string `json:"type"`
	In          string `json:"in"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// openAPIContract is the handler-derived half of one operation. The route
// table still supplies method, path, path parameters, and public/protected.
type openAPIContract struct {
	Summary         string
	Description     string
	Query           []openAPIParameter
	PathNotes       map[string]openAPIParameter
	RequestBody     *openAPIRequestBody
	Responses       map[string]openAPIResp
	SkipDomainError bool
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

	contracts := openAPIContracts()
	paths := make(map[string]openAPIPathItem, len(routes))
	tagSeen := map[string]bool{}
	var tags []openAPITag
	opIDs := map[string]string{}
	used := map[string]bool{}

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

		contractKey := method + " " + pattern
		contract, ok := contracts[contractKey]
		if !ok {
			return nil, fmt.Errorf("openapi: missing contract for %s", contractKey)
		}
		used[contractKey] = true

		params, err := openAPIPathParameters(pattern)
		if err != nil {
			return nil, fmt.Errorf("openapi: %s %s: %w", method, pattern, err)
		}
		for i, param := range params {
			if note, ok := contract.PathNotes[param.Name]; ok {
				if note.Description != "" {
					params[i].Description = note.Description
				}
				if note.Schema.Type != "" || note.Schema.Format != "" || note.Schema.Pattern != "" {
					params[i].Schema = note.Schema
					if params[i].Schema.Type == "" {
						params[i].Schema.Type = "string"
					}
				}
			}
		}
		params = append(params, contract.Query...)

		opID := openAPIOperationID(method, pattern)
		if prev, exists := opIDs[opID]; exists {
			return nil, fmt.Errorf("openapi: operationId %q collides (%s and %s %s)", opID, prev, method, pattern)
		}
		opIDs[opID] = contractKey

		tag := openAPITagName(pattern)
		if !tagSeen[tag] {
			tagSeen[tag] = true
			tags = append(tags, openAPITag{Name: tag})
		}

		responses := map[string]openAPIResp{}
		for status, resp := range contract.Responses {
			responses[status] = resp
		}
		if _, ok := responses["429"]; !ok {
			responses["429"] = jsonErrorResponse("Rate limited. Body is {\"error\":\"RateLimited\"}.", "RateLimited")
		}
		if !rt.public {
			if _, ok := responses["401"]; !ok {
				responses["401"] = jsonErrorResponse("Missing or invalid session cookie. Body is {\"error\":\"Unauthorized\"}.", "UnauthorizedError")
			}
		}
		if _, ok := responses["500"]; !ok && !contract.SkipDomainError {
			responses["500"] = textResponse("Internal error. Body is the plain text \"internal error\".")
		}

		op := openAPIOperation{
			Tags:        []string{tag},
			Summary:     contract.Summary,
			Description: contract.Description,
			OperationID: opID,
			Parameters:  params,
			RequestBody: contract.RequestBody,
			Responses:   responses,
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

	for key := range contracts {
		if !used[key] {
			return nil, fmt.Errorf("openapi: contract %s has no route", key)
		}
	}

	return &openAPIDoc{
		OpenAPI: "3.0.3",
		Info: openAPIInfo{
			Title:   "Financy HTTP API",
			Version: openAPIInfoVersion,
			Description: "OpenAPI 3 document generated from (*httpapi.Server).routes() and the matching handlers in internal/httpapi. " +
				"Each registered method and path template is one operation. Path parameters come from {name} segments. " +
				"Query parameters, request bodies, response schemas, and status codes are taken from the handler decode structs, query reads, JSON helpers, and status writes. " +
				"Amounts and other minor-unit quantities are decimal strings. " +
				"Public routes declare security: []; every other route requires the " + auth.SessionCookieName + " session cookie. " +
				"Protected routes can return 401 {\"error\":\"Unauthorized\"}. Every route can return 429 {\"error\":\"RateLimited\"}. " +
				"Domain errors are JSON {\"error\",\"message\"}. Several handlers also return 400 or 500 as text/plain. " +
				"The process version is reported by GET /api/health, not by this document. " +
				"The live document is served at GET " + OpenAPISpecPath + " and is also committed at docs/openapi.json. " +
				"An unmatched method and path returns 404 JSON whose message says to check GET " + OpenAPISpecPath + ". " +
				"POST /api/auth/dev is registered and returns that same 404 unless local DEV_LOGIN is set. POST /api/exchanges is registered and always returns 410. " +
				"Regenerate with go generate ./internal/httpapi (see docs/technical/12-http-api.md).",
		},
		Tags:  tags,
		Paths: paths,
		Components: openAPIComponents{
			Schemas: openAPISchemas(),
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

func (s *Server) getOpenAPI(w http.ResponseWriter, _ *http.Request) {
	raw, err := marshalOpenAPI(s.routes())
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func writeUnmatchedRoute(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{
		"error":   "NotFound",
		"message": UnmatchedRouteMessage,
	})
}

// unmatchedOrMux sits in front of session auth. A path that matches no
// registered route returns 404 with a pointer to the OpenAPI document, even
// when the caller has no session. A matched path with the wrong method keeps
// the mux 405. Matched routes continue through RequireSession.
func unmatchedOrMux(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, pattern := mux.Handler(r)
		if pattern != "" {
			next.ServeHTTP(w, r)
			return
		}
		rec := &statusRecorder{header: make(http.Header)}
		h.ServeHTTP(rec, r)
		if rec.code == http.StatusMethodNotAllowed {
			for k, vals := range rec.header {
				w.Header()[k] = vals
			}
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write(rec.body)
			return
		}
		writeUnmatchedRoute(w)
	})
}

type statusRecorder struct {
	header http.Header
	code   int
	body   []byte
}

func (s *statusRecorder) Header() http.Header { return s.header }

func (s *statusRecorder) Write(p []byte) (int, error) {
	if s.code == 0 {
		s.code = http.StatusOK
	}
	s.body = append(s.body, p...)
	return len(p), nil
}

func (s *statusRecorder) WriteHeader(status int) {
	if s.code == 0 {
		s.code = status
	}
}
