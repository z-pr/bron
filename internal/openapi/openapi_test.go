package openapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.yaml.in/yaml/v3"

	"github.com/z-pr/bron/internal/handler"
	"github.com/z-pr/bron/internal/router"
)

func TestSpecValidYAMLAndStructure(t *testing.T) {
	var doc map[string]any
	if err := yaml.Unmarshal(Spec(), &doc); err != nil {
		t.Fatalf("unmarshal openapi.yaml: %v", err)
	}

	if v, _ := doc["openapi"].(string); v != "3.1.0" {
		t.Fatalf("openapi version = %q, want 3.1.0", v)
	}

	info, _ := doc["info"].(map[string]any)
	if title, _ := info["title"].(string); title == "" {
		t.Fatal("info.title is empty")
	}
	if ver, _ := info["version"].(string); ver == "" {
		t.Fatal("info.version is empty")
	}

	paths, _ := doc["paths"].(map[string]any)
	if len(paths) == 0 {
		t.Fatal("paths is empty")
	}

	checkRefs(t, doc, doc, "")
}

func TestSpecMatchesRouterRoutes(t *testing.T) {
	r := router.New(router.RateLimits{Disabled: true})
	r.Route("/api/v1", func(r chi.Router) {
		handler.MountUsers(r, nil, nil, nil, "test-secret", nil)
		handler.MountStaff(r, nil, nil, nil, nil, nil, nil, "test-secret", nil)
		handler.MountHotels(r, nil, nil, "test-secret", nil)
		handler.MountBookings(r, nil, "test-secret", nil)
	})

	routerRoutes := make(map[string]struct{})
	err := chi.Walk(r, func(
		method, route string,
		_ http.Handler,
		_ ...func(http.Handler) http.Handler,
	) error {
		routerRoutes[method+" "+normalizePath(route)] = struct{}{}
		return nil
	})
	if err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}

	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(Spec(), &doc); err != nil {
		t.Fatalf("unmarshal openapi.yaml: %v", err)
	}

	specRoutes := make(map[string]struct{})
	for path, methods := range doc.Paths {
		for m := range methods {
			upper := strings.ToUpper(m)
			switch upper {
			case http.MethodGet,
				http.MethodPost,
				http.MethodPut,
				http.MethodPatch,
				http.MethodDelete,
				http.MethodHead,
				http.MethodOptions:
				specRoutes[upper+" "+normalizePath(path)] = struct{}{}
			}
		}
	}

	for route := range routerRoutes {
		if _, ok := specRoutes[route]; !ok {
			t.Errorf("router route %q is missing from openapi.yaml", route)
		}
	}
	for route := range specRoutes {
		if _, ok := routerRoutes[route]; !ok {
			t.Errorf("openapi.yaml route %q does not exist in router", route)
		}
	}
}

func TestMountEndpoints(t *testing.T) {
	r := chi.NewRouter()
	Mount(r)

	t.Run("spec", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, SpecPath, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/yaml") {
			t.Fatalf("Content-Type = %q, want application/yaml", ct)
		}
		if rec.Body.String() != string(Spec()) {
			t.Fatal("response body does not match Spec()")
		}
	})

	t.Run("docs", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, DocsPath, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Fatalf("Content-Type = %q, want text/html", ct)
		}
		if !strings.Contains(rec.Body.String(), SpecPath) {
			t.Fatalf("docs HTML does not reference %q", SpecPath)
		}
	})
}

func normalizePath(p string) string {
	if len(p) > 1 {
		return strings.TrimRight(p, "/")
	}
	return p
}

func checkRefs(t *testing.T, root map[string]any, node any, at string) {
	t.Helper()

	switch v := node.(type) {
	case map[string]any:
		if ref, ok := v["$ref"].(string); ok {
			if !strings.HasPrefix(ref, "#/") {
				t.Errorf("%s: unsupported $ref %q", at, ref)
			} else if !resolvePointer(root, ref[2:]) {
				t.Errorf("%s: unresolved $ref %q", at, ref)
			}
		}
		for k, child := range v {
			checkRefs(t, root, child, at+"."+k)
		}
	case []any:
		for i, child := range v {
			checkRefs(t, root, child, at+"[]")
			_ = i
		}
	}
}

func resolvePointer(root map[string]any, pointer string) bool {
	var cur any = root
	for part := range strings.SplitSeq(pointer, "/") {
		part = strings.ReplaceAll(part, "~1", "/")
		part = strings.ReplaceAll(part, "~0", "~")
		m, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		next, exists := m[part]
		if !exists {
			return false
		}
		cur = next
	}
	return true
}
