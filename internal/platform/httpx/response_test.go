package httpx

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/limnova/lim-tools-backend/internal/platform/logging"
)

func TestResponseEncodingFailure(t *testing.T) {
	router := gin.New()
	router.GET("/", func(c *gin.Context) {
		Respond(c, http.StatusCreated, make(chan int))
	}, func(c *gin.Context) {
		t.Error("continued after failing to encode response")
	})
	var logs bytes.Buffer
	resp := httptest.NewRecorder()
	Middleware(logging.New(&logs, slog.LevelInfo), router).ServeHTTP(resp, httptest.NewRequest("GET", "/", nil))
	var p Problem
	if err := json.Unmarshal(resp.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if resp.Code != 500 || p.Status != 500 || p.Detail != "服务内部错误" || resp.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("unexpected response: %d %s", resp.Code, resp.Body)
	}
	if !bytes.Contains(logs.Bytes(), []byte("*json.UnsupportedTypeError")) {
		t.Fatalf("missing encoding error type in log: %s", &logs)
	}
}

func TestNoContent(t *testing.T) {
	router := gin.New()
	router.DELETE("/", func(c *gin.Context) {
		Respond(c, http.StatusNoContent, nil)
	})
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest("DELETE", "/", nil))
	if resp.Code != 204 || resp.Body.Len() != 0 || resp.Header().Get("Content-Type") != "" {
		t.Fatalf("expected empty 204, got %d %s %s", resp.Code, resp.Header(), resp.Body)
	}
}
