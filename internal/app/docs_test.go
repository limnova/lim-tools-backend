package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

func TestOpenAPIRoutes(t *testing.T) {
	router := newRouter(nil, nil, nil)
	param := regexp.MustCompile(`[:*]([^/]+)`)
	for prefix, version := range map[string]string{"/openapi": "3.1.0", "/openapi-3.0": "3.0.3"} {
		t.Run(version, func(t *testing.T) {
			get := func(ext string) []byte {
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, httptest.NewRequest("GET", prefix+"."+ext, nil))
				if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/openapi+"+ext {
					t.Fatalf("invalid %s response: %d %v", ext, rec.Code, rec.Header())
				}
				return rec.Body.Bytes()
			}
			data := get("json")
			var spec struct {
				OpenAPI string
				Paths   map[string]map[string]struct {
					OperationID string
					Responses   map[string]struct {
						Headers map[string]struct{ Required bool }
					}
				}
				Components struct {
					Schemas map[string]struct{ Required []string }
				}
			}
			if err := json.Unmarshal(data, &spec); err != nil || spec.OpenAPI != version {
				t.Fatalf("expected OpenAPI %s, got %q (error %v)", version, spec.OpenAPI, err)
			}
			fromYAML, err := yaml.YAMLToJSON(get("yaml"))
			if err != nil || string(fromYAML) != string(data) {
				t.Fatalf("JSON and YAML specifications differ: %v", err)
			}
			if !slices.Contains(spec.Components.Schemas["ErrorModel"].Required, "requestId") {
				t.Error("ErrorModel must include requestId")
			}

			// HEAD mirrors GET. The interactive docs and schemas describe no business operations.
			for _, route := range router.Routes() {
				if route.Method == http.MethodHead || route.Path == "/docs" || strings.HasPrefix(route.Path, "/openapi") {
					continue
				}
				path := param.ReplaceAllString(route.Path, "{$1}")
				method := strings.ToLower(route.Method)
				operation := spec.Paths[path][method]
				if operation.OperationID == "" {
					t.Errorf("missing operation for %s %s", route.Method, path)
				}
				for status, response := range operation.Responses {
					if !response.Headers["X-Request-ID"].Required {
						t.Errorf("missing X-Request-ID for %s %s %s", route.Method, path, status)
					}
				}
				delete(spec.Paths[path], method)
			}
			for path, methods := range spec.Paths {
				for method := range methods {
					t.Errorf("missing route for %s %s", method, path)
				}
			}
		})
	}
}
