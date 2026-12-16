package database

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"
)

func TestConnectionError(t *testing.T) {
	err := &connectionError{cause: fmt.Errorf("private-user@private-host: %w", syscall.ECONNREFUSED)}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatal("lost original connection error")
	}
	if strings.Contains(err.Error(), "private-") || !strings.Contains(err.Error(), "connection_refused") {
		t.Fatalf("unexpected connection diagnostic: %s", err)
	}
}
