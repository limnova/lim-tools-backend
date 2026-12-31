package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/httpx"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
	"github.com/limnova/lim-tools-backend/internal/platform/logging"
)

type failingRepo struct {
	projects.Repository
	err error
}

func (r failingRepo) Rename(context.Context, identity.Actor, int64, int64, string) (projects.Project, error) {
	return projects.Project{}, r.err
}

type accessLog struct {
	Level        string
	Message      string `json:"msg"`
	RequestID    string `json:"request_id"`
	Method       string
	Route        string
	Status       int
	DurationMS   *float64 `json:"duration_ms"`
	ResponseSize *int     `json:"response_bytes"`
	ProblemType  string   `json:"problem_type"`
	ErrorType    string   `json:"error_type"`
}

func assertProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, problemType string) {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("unexpected content type %q, body %q", got, rec.Body.String())
	}
	p := decode[httpx.Problem](t, rec, status)
	if p.RequestID != rec.Header().Get("X-Request-ID") || p.Status != status ||
		p.Title != http.StatusText(status) || p.Detail == "" || p.Type != problemType {
		t.Errorf("unexpected problem: %+v", p)
	}
	if status == 405 && !slices.Contains(strings.Split(rec.Header().Get("Allow"), ", "), "GET") {
		t.Error("missing GET in Allow header")
	}
	if strings.Contains(rec.Body.String(), "private-database-detail") || strings.Contains(rec.Body.String(), "private-error") {
		t.Errorf("internal error in response: %s", rec.Body)
	}
}

func TestHTTPResponsesAndAccessLogs(t *testing.T) {
	const rename = `{"name":"private-body","version":1}`
	internal := errors.New("private-database-detail")
	conflict := fmt.Errorf("private-error: %w", projects.ErrConflict)
	timeout := fmt.Errorf("private-error: %w", context.DeadlineExceeded)
	for _, tc := range []struct {
		name, method, path, body string
		err                      error
		status                   int
		level, route, problem    string
	}{
		{"success", "GET", collection, "", nil, 200, "INFO", collection, ""},
		{"unknown route", "GET", "/private-path?token=private-query", "", nil, 404, "WARN", "", ""},
		{"method", "PATCH", collection + "/123456789", "", nil, 405, "WARN", "", ""},
		{"invalid query", "GET", collection + "?private-key=private-value", "", nil, 422, "WARN", collection, ""},
		{"malformed query", "GET", collection + "?limit=%zz", "", nil, 422, "WARN", collection, ""},
		{"bad JSON", "POST", collection, "private-body", nil, 400, "WARN", collection, ""},
		{"cross-site", "POST", collection, `{"name":"private-body"}`, nil, 403, "WARN", "", ""},
		{"absent", "GET", collection + "/123456789", "", nil, 404, "WARN", collection + "/:id", "urn:react-demo:project-not-found"},
		{"wrapped conflict", "PUT", collection + "/1", rename, conflict, 409, "WARN", collection + "/:id", "urn:react-demo:project-version-conflict"},
		{"deadline", "PUT", collection + "/1", rename, timeout, 504, "ERROR", collection + "/:id", ""},
		{"unavailable", "GET", "/readyz", "", internal, 503, "ERROR", "/readyz", ""},
		{"unexpected", "PUT", collection + "/1", rename, internal, 500, "ERROR", collection + "/:id", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			h := ownerHandler(failingRepo{newMemoryRepo(), tc.err}, func(context.Context) error {
				return tc.err
			}, logging.New(&logs, slog.LevelInfo))
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("X-Request-ID", "private-client-id")
			req.Header.Set("Authorization", "Bearer private-token")
			req.Header.Set("Cookie", "session=private-cookie")
			if tc.status == http.StatusForbidden {
				req.Header.Set("Sec-Fetch-Site", "cross-site")
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			expect(t, rec, tc.status)
			id := rec.Header().Get("X-Request-ID")
			if id == "private-client-id" {
				t.Error("accepted untrusted request ID")
			}
			if tc.status >= 400 {
				assertProblem(t, rec, tc.status, tc.problem)
			}
			var entry accessLog
			if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
				t.Fatalf("expected one JSON access log: %v, %s", err, &logs)
			}
			if entry.Level != tc.level || entry.Message != "http request" || entry.RequestID != id ||
				entry.Method != tc.method || entry.Route != tc.route || entry.Status != tc.status ||
				entry.ProblemType != tc.problem || entry.DurationMS == nil || *entry.DurationMS < 0 ||
				entry.ResponseSize == nil || *entry.ResponseSize != rec.Body.Len() {
				t.Errorf("unexpected access log: %s", &logs)
			}
			if tc.status >= 500 && entry.ErrorType == "" {
				t.Errorf("no error classification: %s", &logs)
			}
			if strings.Contains(logs.String(), "private-") || strings.Contains(logs.String(), "123456789") {
				t.Errorf("sensitive request data in log: %s", &logs)
			}
		})
	}
}

func TestBodyReadFailure(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{
		{os.ErrDeadlineExceeded, 408},
		{errors.New("private-error"), 500},
	} {
		var logs bytes.Buffer
		h := ownerHandler(newMemoryRepo(), nil, logging.New(&logs, slog.LevelInfo))
		req := httptest.NewRequest("POST", collection, iotest.ErrReader(tc.err))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assertProblem(t, rec, tc.status, "")
		if strings.Contains(logs.String(), "private-error") {
			t.Fatalf("internal read error logged: %s", &logs)
		}
	}
}
