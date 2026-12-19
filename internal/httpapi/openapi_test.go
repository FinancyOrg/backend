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
		if len(op.Parameters) != len(wantParams) {
			t.Errorf("%s %s: parameters %d, want %d", rt.method, rt.pattern, len(op.Parameters), len(wantParams))
		}
		for i := range wantParams {
			if i >= len(op.Parameters) {
				break
			}
			if op.Parameters[i].Name != wantParams[i].Name || op.Parameters[i].In != "path" || !op.Parameters[i].Required {
				t.Errorf("%s %s: parameter %+v, want %+v", rt.method, rt.pattern, op.Parameters[i], wantParams[i])
			}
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
}
