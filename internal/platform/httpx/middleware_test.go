package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/limnova/lim-tools-backend/internal/platform/logging"
)

func TestRecoveryAndRequestLog(t *testing.T) {
	var logs bytes.Buffer
	logger := logging.New(&logs, slog.LevelInfo)
	handler := Middleware(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Deadline(); !ok {
			t.Error("request has no deadline")
		}
		r.Pattern = "/items/:id"
		panic("internal failure")
	}))
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, httptest.NewRequest("GET", "/items/private-id?token=private-query", nil))
	var p Problem
	if err := json.Unmarshal(resp.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	id := resp.Header().Get("X-Request-ID")
	if id == "" || resp.Code != 500 || p.Status != 500 || p.RequestID != id || strings.Contains(resp.Body.String(), "internal failure") {
		t.Fatalf("unexpected panic response: %d %s", resp.Code, resp.Body)
	}
	var event struct {
		Level, Stack, Route string
		Status              int
		RequestID           string `json:"request_id"`
		ErrorType           string `json:"error_type"`
	}
	if err := json.Unmarshal(logs.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	if event.Level != "ERROR" || event.Status != 500 || event.RequestID != id || event.Stack == "" ||
		event.ErrorType != "panic" || event.Route != "/items/:id" ||
		strings.Contains(logs.String(), "private-") || strings.Contains(logs.String(), "internal failure") {
		t.Fatalf("unexpected log: %s", &logs)
	}
}

func TestAbortDoesNotRewriteResponse(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cause  any
		body   string
		status int
		level  string
	}{
		{"panic after write", "private-error", "partial", 201, "ERROR"},
		{"explicit abort", http.ErrAbortHandler, "", 0, "WARN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			h := Middleware(logging.New(&logs, slog.LevelInfo), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.body != "" {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				}
				panic(tc.cause)
			}))
			resp := httptest.NewRecorder()
			func() {
				defer func() {
					if recover() != http.ErrAbortHandler {
						t.Fatal("expected net/http to abort the connection")
					}
				}()
				h.ServeHTTP(resp, httptest.NewRequest("GET", "/", nil))
			}()
			var entry struct {
				Status  int
				Level   string
				Aborted bool
				Stack   string
			}
			if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
				t.Fatal(err)
			}
			if resp.Body.String() != tc.body || !entry.Aborted || entry.Status != tc.status || entry.Level != tc.level ||
				(entry.Stack == "") != (tc.cause == http.ErrAbortHandler) || strings.Contains(logs.String(), "private-error") {
				t.Errorf("unexpected response %q or log %s", resp.Body, &logs)
			}
		})
	}
}

func TestCrossSiteWrite(t *testing.T) {
	handler := Middleware(slog.New(slog.DiscardHandler), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("cross-site write reached handler")
	}))
	req := httptest.NewRequest("POST", "/api/v1/projects", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.Code)
	}
}

func TestConcurrentRequestLoggers(t *testing.T) {
	var logs bytes.Buffer
	h := Middleware(logging.New(&logs, slog.LevelInfo), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logging.FromContext(r.Context()).Info("business event", "operation", r.Header.Get("Test-Operation"))
		w.WriteHeader(http.StatusNoContent)
	}))
	const count = 24
	var wg sync.WaitGroup
	ids := make([]string, count)
	for i := range count {
		wg.Go(func() {
			req := httptest.NewRequest("GET", "/", nil)
			req.Header.Set("Test-Operation", strconv.Itoa(i))
			resp := httptest.NewRecorder()
			h.ServeHTTP(resp, req)
			ids[i] = resp.Header().Get("X-Request-ID")
		})
	}
	wg.Wait()

	events := make(map[string]string)
	access := make(map[string]int)
	dec := json.NewDecoder(&logs)
	for dec.More() {
		var entry struct {
			ID        string `json:"request_id"`
			Message   string `json:"msg"`
			Operation string
		}
		if err := dec.Decode(&entry); err != nil {
			t.Fatal(err)
		}
		switch entry.Message {
		case "business event":
			events[entry.ID] = entry.Operation
		case "http request":
			access[entry.ID]++
		default:
			t.Fatalf("unexpected event %q", entry.Message)
		}
	}
	if len(events) != count || len(access) != count {
		t.Fatalf("expected %d unique request IDs, got %d business and %d access IDs", count, len(events), len(access))
	}
	for i, id := range ids {
		if id == "" || access[id] != 1 || events[id] != strconv.Itoa(i) {
			t.Fatalf("incorrect correlation for request %d, ID %q", i, id)
		}
	}
}

type failingWriter struct{ *httptest.ResponseRecorder }

func (w failingWriter) Write(p []byte) (int, error) {
	n, _ := w.ResponseRecorder.Write(p[:1])
	return n, errors.New("private network failure")
}

func TestWriteFailure(t *testing.T) {
	var logs bytes.Buffer
	h := Middleware(logging.New(&logs, slog.LevelInfo), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("response"))
	}))
	h.ServeHTTP(failingWriter{httptest.NewRecorder()}, httptest.NewRequest("GET", "/", nil))
	var entry struct {
		Level   string
		Aborted bool
		Bytes   int `json:"response_bytes"`
	}
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Level != "WARN" || !entry.Aborted || entry.Bytes != 1 || strings.Contains(logs.String(), "private") {
		t.Errorf("unexpected write failure log: %s", &logs)
	}
}
