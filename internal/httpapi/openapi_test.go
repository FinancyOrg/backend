package httpapi

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/FinancyOrg/backend/internal/auth"
)

// TestOpenAPISpecMatchesRoutes fails when docs/openapi.json drifts from
// (*Server).routes(). Set UPDATE_OPENAPI=1 to rewrite the committed file.
func TestOpenAPISpecMatchesRoutes(t *testing.T) {
	routes := (&Server{}).routes()
	got, err := marshalOpenAPI(routes)
	if err != nil {
		t.Fatal(err)
	}

	path, err := committedOpenAPIPath()
	if err != nil {
		t.Fatal(err)
	}

	if os.Getenv("UPDATE_OPENAPI") == "1" {
		if err := writeCommittedOpenAPI(routes); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", path)
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read committed spec %s: %v (regenerate with go generate ./internal/httpapi)", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("committed OpenAPI spec drifted from routes(); regenerate with:\n  go generate ./internal/httpapi\n  # or: UPDATE_OPENAPI=1 go test ./internal/httpapi -run TestOpenAPISpecMatchesRoutes -count=1")
	}

	assertOpenAPICoversRoutes(t, got, routes)
}

func TestOpenAPIPathParameters(t *testing.T) {
	params, err := openAPIPathParameters("/api/prices/{commodity}/{quote}")
	if err != nil {
		t.Fatal(err)
	}
	if len(params) != 2 || params[0].Name != "commodity" || params[1].Name != "quote" {
		t.Fatalf("params %+v", params)
	}
	if _, err := openAPIPathParameters("/api/accounts/{id"); err == nil {
		t.Fatal("expected malformed path to fail")
	}
}

func TestOpenAPIRejectsDuplicateRoute(t *testing.T) {
	_, err := marshalOpenAPI([]route{
		{"GET", "/api/health", nil, true},
		{"GET", "/api/health", nil, true},
	})
	if err == nil {
		t.Fatal("expected duplicate route to fail")
	}
}

func assertOpenAPICoversRoutes(t *testing.T, raw []byte, routes []route) {
	t.Helper()

	var doc openAPIDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.OpenAPI != "3.0.3" {
		t.Fatalf("openapi %q", doc.OpenAPI)
	}
	if doc.Info.Version != openAPIInfoVersion {
		t.Fatalf("info.version %q, want %q", doc.Info.Version, openAPIInfoVersion)
	}
	scheme, ok := doc.Components.SecuritySchemes["sessionCookie"]
	if !ok || scheme.In != "cookie" || scheme.Name != auth.SessionCookieName {
		t.Fatalf("session cookie scheme %+v", scheme)
	}

	seen := 0
	for _, rt := range routes {
		item, ok := doc.Paths[rt.pattern]
		if !ok {
			t.Errorf("spec missing path %s", rt.pattern)
			continue
		}
		op, ok := item[strings.ToLower(rt.method)]
		if !ok {
			t.Errorf("spec missing %s %s", rt.method, rt.pattern)
			continue
		}
		seen++

		wantParams, err := openAPIPathParameters(rt.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if len(op.Parameters) < len(wantParams) {
			t.Errorf("%s %s: parameters %d, want at least %d path params", rt.method, rt.pattern, len(op.Parameters), len(wantParams))
		}
		for i := range wantParams {
			if i >= len(op.Parameters) {
				break
			}
			if op.Parameters[i].Name != wantParams[i].Name || op.Parameters[i].In != "path" || !op.Parameters[i].Required {
				t.Errorf("%s %s: parameter %+v, want %+v", rt.method, rt.pattern, op.Parameters[i], wantParams[i])
			}
		}
		for _, param := range op.Parameters[len(wantParams):] {
			if param.In != "query" {
				t.Errorf("%s %s: extra parameter %+v is not a query parameter", rt.method, rt.pattern, param)
			}
		}
		if len(op.Responses) == 0 {
			t.Errorf("%s %s: no responses", rt.method, rt.pattern)
		}
		if _, ok := op.Responses["429"]; !ok {
			t.Errorf("%s %s: missing 429", rt.method, rt.pattern)
		}
		if !rt.public {
			if _, ok := op.Responses["401"]; !ok {
				t.Errorf("%s %s: missing 401", rt.method, rt.pattern)
			}
		}
		documented := false
		for status := range op.Responses {
			if status != "401" && status != "429" && status != "500" {
				documented = true
			}
		}
		if !documented {
			t.Errorf("%s %s: responses only cover middleware outcomes", rt.method, rt.pattern)
		}

		if op.Security == nil {
			t.Errorf("%s %s: security omitted", rt.method, rt.pattern)
			continue
		}
		if rt.public {
			if len(*op.Security) != 0 {
				t.Errorf("%s %s: public route has security %+v", rt.method, rt.pattern, *op.Security)
			}
			continue
		}
		if len(*op.Security) != 1 {
			t.Errorf("%s %s: protected security %+v", rt.method, rt.pattern, *op.Security)
			continue
		}
		if _, ok := (*op.Security)[0]["sessionCookie"]; !ok {
			t.Errorf("%s %s: protected route missing sessionCookie", rt.method, rt.pattern)
		}
	}

	ops := 0
	for _, item := range doc.Paths {
		ops += len(item)
	}
	if ops != len(routes) || seen != len(routes) {
		t.Errorf("spec has %d operations, routes() has %d", ops, len(routes))
	}
	if len(doc.Components.Schemas) == 0 {
		t.Error("spec has no component schemas")
	}
	fx, ok := doc.Paths["/api/v1/fx/rate"]["get"]
	if !ok {
		t.Fatal("missing GET /api/v1/fx/rate")
	}
	requiredQuery := map[string]bool{}
	for _, param := range fx.Parameters {
		if param.In == "query" && param.Required {
			requiredQuery[param.Name] = true
		}
	}
	if !requiredQuery["from"] || !requiredQuery["to"] {
		t.Errorf("fx rate query params %+v", fx.Parameters)
	}
	created, ok := doc.Paths["/api/v1/transaction"]["post"]
	if !ok || created.RequestBody == nil {
		t.Fatal("POST /api/v1/transaction is missing a request body")
	}
	if _, ok := doc.Paths[OpenAPISpecPath]["get"]; !ok {
		t.Fatal("spec does not document GET " + OpenAPISpecPath)
	}
}

func TestOpenAPIRejectsMissingContract(t *testing.T) {
	_, err := marshalOpenAPI([]route{
		{"GET", "/api/not-a-real-route", nil, true},
	})
	if err == nil {
		t.Fatal("expected a route without a contract to fail")
	}
}
