package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
)

const collection = "/api/v1/projects"

func request(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("want %d, got %d: %s", status, rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("missing request ID")
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	expect(t, rec, status)
	var value T
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestProjects(t *testing.T) {
	testProjects(t, newMemoryRepo())
}

// Run the same HTTP contract against the test double and a migrated PostgreSQL schema.
func testProjects(t *testing.T, repo projects.Repository) {
	h := ownerHandler(repo, func(context.Context) error { return nil }, slog.New(slog.DiscardHandler))
	do := func(method, path, body string) *httptest.ResponseRecorder { return request(h, method, path, body) }
	empty := decode[projects.Page](t, do("GET", collection, ""), 200)
	if empty.Items == nil || len(empty.Items) > 0 || empty.NextAfter != 0 {
		t.Fatalf("invalid empty page: %#v", empty)
	}
	first := decode[projects.Project](t, do("POST", collection, `{"name":"  示例 A  "}`), 201)
	if first.Name != "示例 A" || first.Version != 1 || first.ID < 1 || first.CreatedAt.IsZero() {
		t.Fatalf("invalid project: %+v", first)
	}
	// Whitespace around a 100-rune name must be trimmed before length enforcement.
	maxName := strings.Repeat("项", projects.MaxNameLength)
	padded := decode[projects.Project](t, do("POST", collection, fmt.Sprintf(`{"name":"  %s  "}`, maxName)), 201)
	if padded.Name != maxName {
		t.Fatalf("padded max name mismatch: %q", padded.Name)
	}
	expect(t, do("DELETE", fmt.Sprintf("%s/%d?version=1", collection, padded.ID), ""), 204)
	duplicate := decode[map[string]any](t, do("POST", collection, `{"name":"示例 A"}`), 409)
	if duplicate["type"] != "urn:react-demo:project-name-taken" {
		t.Fatalf("unexpected conflict: %v", duplicate)
	}
	second := decode[projects.Project](t, do("POST", collection, `{"name":"示例 B"}`), 201)
	page := decode[projects.Page](t, do("GET", collection+"?limit=1", ""), 200)
	if len(page.Items) != 1 || page.Items[0] != first || page.NextAfter != first.ID {
		t.Fatalf("invalid first page: %+v", page)
	}
	path := fmt.Sprintf("%s/%d", collection, first.ID)
	expect(t, do("PUT", path, `{"name":"示例 B","version":1}`), 409)

	// Both clients read version 1. Only one write may commit.
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, name := range []string{"设计", "实现"} {
		go func() {
			results <- do("PUT", path, fmt.Sprintf(`{"name":%q,"version":1}`, name))
		}()
	}
	a, b := <-results, <-results
	if a.Code != 200 {
		a, b = b, a
	}
	updated := decode[projects.Project](t, a, 200)
	conflict := decode[map[string]any](t, b, 409)
	if updated.Version != 2 || conflict["type"] != "urn:react-demo:project-version-conflict" {
		t.Fatalf("expected an update and a version conflict: %v, %v", updated, conflict)
	}
	if got := decode[projects.Project](t, do("GET", path, ""), 200); got != updated {
		t.Fatalf("read after update: %v, want %v", got, updated)
	}
	expect(t, do("DELETE", path+"?version=1", ""), 409)
	expect(t, do("DELETE", path+"?version=2", ""), 204)
	expect(t, do("GET", path, ""), 404)
	expect(t, do("DELETE", path+"?version=2", ""), 404)
	expect(t, do("PUT", path, `{"name":"示例 C","version":2}`), 404)

	// The cursor remains valid after deleting the preceding record.
	next := collection + "?limit=1&after=" + strconv.FormatInt(page.NextAfter, 10)
	page = decode[projects.Page](t, do("GET", next, ""), 200)
	if len(page.Items) != 1 || page.Items[0] != second || page.NextAfter != 0 {
		t.Fatalf("invalid last page: %+v", page)
	}
}

func TestValidation(t *testing.T) {
	h := ownerHandler(newMemoryRepo(), nil, slog.New(slog.DiscardHandler))
	for _, tc := range []struct {
		method, suffix, body string
		status               int
	}{
		{"POST", "", `{"name":"  "}`, 422},
		{"POST", "", `{"name":"\u0000"}`, 422},
		{"POST", "", `{"name":"ok","extra":1}`, 422},
		{"POST", "", `{"name":12}`, 422},
		{"POST", "", `{"name":"` + strings.Repeat("字", 101) + `"}`, 422},
		{"POST", "", "", 400},
		{"POST", "", `{"name":`, 400},
		{"POST", "", `{"name":"ok"}{}`, 400},
		{"POST", "", strings.Repeat("x", 17<<10), 413},
		{"POST", "?limit=1", `{"name":"ok"}`, 422},
		{"GET", "?limit=0", "", 422},
		{"GET", "?limit=101", "", 422},
		{"GET", "?limit=x", "", 422},
		{"GET", "?after=-1", "", 422},
		{"GET", "?unexpected=1", "", 422},
		{"GET", "/1?limit=1", "", 422},
		{"GET", "/x", "", 422},
		{"GET", "/0", "", 422},
		{"DELETE", "/1", "", 422},
		{"DELETE", "/1?version=0", "", 422},
		{"DELETE", "/1?version=1&force=1", "", 422},
		{"PUT", "/1", `{"name":"one"}`, 422},
		{"PUT", "/1", `{"name":"one","version":0}`, 422},
		{"PUT", "/1", `{"name":"one","version":1.5}`, 422},
	} {
		t.Run(tc.method+tc.suffix, func(t *testing.T) {
			rec := request(h, tc.method, collection+tc.suffix, tc.body)
			if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") {
				t.Fatalf("invalid error type: %v", rec.Header())
			}
			problem := decode[struct {
				Title  string
				Detail string
				Status int
			}](t, rec, tc.status)
			if problem.Status != tc.status || problem.Title == "" || problem.Detail == "" {
				t.Fatalf("invalid problem response: %+v", problem)
			}
		})
	}
}

func TestProjectHTTPContract(t *testing.T) {
	var logs strings.Builder
	h := ownerHandler(newMemoryRepo(), nil, slog.New(slog.NewJSONHandler(&logs, nil)))
	for _, tc := range []struct {
		contentType string
		status      int
	}{
		{"text/plain", 415},
		{"application/json; charset=utf-8", 201},
		{"application/vnd.example+json", 201},
	} {
		body := fmt.Sprintf(`{"name":%q}`, tc.contentType)
		req := httptest.NewRequest("POST", collection, strings.NewReader(body))
		req.Header.Set("Content-Type", tc.contentType)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		expect(t, rec, tc.status)
	}
	expect(t, request(h, "HEAD", collection, ""), 200)
	expect(t, request(h, "PATCH", collection+"/1", ""), 405)
	expect(t, request(h, "GET", collection+"/", ""), 404)
	expect(t, request(h, "GET", collection+"/987654321", ""), 404)
	if !strings.Contains(logs.String(), collection+"/") || strings.Contains(logs.String(), "987654321") {
		t.Fatalf("expected a route template in the request log: %s", logs.String())
	}
}

func TestProbesAndDocs(t *testing.T) {
	h := ownerHandler(newMemoryRepo(), func(context.Context) error {
		return errors.New("secret connection detail")
	}, slog.New(slog.DiscardHandler))
	expect(t, request(h, "GET", "/healthz", ""), 200)
	ready := request(h, "GET", "/readyz", "")
	expect(t, ready, 503)
	if strings.Contains(ready.Body.String(), "secret") {
		t.Fatalf("database details leaked: %s", ready.Body)
	}
	docs := request(h, "GET", "/docs", "")
	expect(t, docs, 200)
	if !strings.Contains(docs.Body.String(), "/openapi.json") {
		t.Fatal("Swagger UI does not reference the API specification")
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	rec := request(h, "GET", "/openapi.json", "")
	expect(t, rec, 200)
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	if len(spec.Paths[collection]) != 2 || len(spec.Paths[collection+"/{id}"]) != 3 {
		t.Fatal("OpenAPI is missing project operations")
	}
}
