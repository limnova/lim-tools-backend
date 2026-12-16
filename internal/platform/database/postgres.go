package database

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/limnova/lim-tools-backend/internal/platform/logging"
)

// Open requires an explicit database name. Never fall back to libpq's default database.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || len(u.Path) < 2 {
		return nil, errors.New("expected a PostgreSQL URL including a database name")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		// A parse error can contain credentials from the original DSN.
		return nil, errors.New("invalid PostgreSQL configuration")
	}
	cfg.ConnectTimeout = 5 * time.Second
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, &connectionError{cause: err}
	}
	return db, nil
}

// Driver messages may include the database, user and host. Keep the underlying
// error available to errors.Is and errors.As without printing the connection.
type connectionError struct{ cause error }

func (e *connectionError) Error() string {
	return "connect to PostgreSQL: " + logging.ErrorType(e.cause) + ", check REACT_DEMO_DATABASE_URL"
}

func (e *connectionError) Unwrap() error { return e.cause }
