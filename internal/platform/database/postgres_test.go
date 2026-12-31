package database

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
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

func TestPostgresErrorHelpers(t *testing.T) {
	uniqueErr := fmt.Errorf("insert: %w", &pgconn.PgError{Code: sqlStateUniqueViolation, ConstraintName: "projects_name_key"})
	if !IsUniqueViolation(uniqueErr, "") {
		t.Error("expected unique violation without constraint filter")
	}
	if !IsUniqueViolation(uniqueErr, "projects_name_key") {
		t.Error("expected unique violation with matching constraint")
	}
	if IsUniqueViolation(uniqueErr, "other_constraint") {
		t.Error("unexpected match for non-matching constraint")
	}

	fkErr := fmt.Errorf("insert: %w", &pgconn.PgError{Code: sqlStateForeignKeyViolation})
	if !IsForeignKeyViolation(fkErr) {
		t.Error("expected foreign key violation")
	}
	if IsForeignKeyViolation(uniqueErr) {
		t.Error("unique violation misclassified as foreign key violation")
	}
}
