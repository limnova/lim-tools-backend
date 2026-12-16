package logging

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"syscall"
	"testing"
)

func TestContextLoggerAndLevel(t *testing.T) {
	if FromContext(t.Context()) != slog.Default() {
		t.Fatal("missing default logger")
	}
	var buf bytes.Buffer
	log := New(&buf, slog.LevelWarn)
	ctx := WithLogger(t.Context(), log.With("request_id", "abc"))
	FromContext(ctx).Info("filtered")
	FromContext(ctx).Warn("visible")
	var event struct {
		Level   string
		Message string `json:"msg"`
		ID      string `json:"request_id"`
	}
	if err := json.Unmarshal(buf.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	if event.Level != "WARN" || event.Message != "visible" || event.ID != "abc" {
		t.Fatalf("unexpected event %s", &buf)
	}
}

func TestErrorType(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{context.Canceled, "canceled"},
		{context.DeadlineExceeded, "deadline_exceeded"},
		{syscall.ECONNREFUSED, "connection_refused"},
		{driver.ErrBadConn, "bad_connection"},
		{errors.Join(&net.OpError{Op: "dial", Err: os.ErrNotExist}), "network_error"},
		{os.ErrDeadlineExceeded, "network_timeout"},
		{&json.UnsupportedValueError{Str: "private"}, "*json.UnsupportedValueError"},
	} {
		err := fmt.Errorf("private data: %w", tc.err)
		if got := ErrorType(err); got != tc.want {
			t.Errorf("unexpected error type %q, want %q", got, tc.want)
		}
	}
}
