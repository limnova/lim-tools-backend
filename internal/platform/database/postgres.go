package database

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/limnova/lim-tools-backend/internal/platform/logging"
)

const (
	defaultMaxOpenConns     = 16
	defaultMaxIdleConns     = 4
	defaultConnMaxLifetime  = 30 * time.Minute
	defaultConnMaxIdleTime  = 5 * time.Minute
	defaultConnectTimeout   = 5 * time.Second
	defaultStatementTimeout = "10s"

	sqlStateUniqueViolation     = "23505"
	sqlStateForeignKeyViolation = "23503"
)

// PoolOptions configures connection pool sizing and timeouts.
// Zero values fall back to conservative defaults suited for a single API process.
type PoolOptions struct {
	MaxOpenConns     int
	MaxIdleConns     int
	ConnMaxLifetime  time.Duration
	ConnMaxIdleTime  time.Duration
	ConnectTimeout   time.Duration
	StatementTimeout string
}

func DefaultPoolOptions() PoolOptions {
	return PoolOptions{
		MaxOpenConns:     defaultMaxOpenConns,
		MaxIdleConns:     defaultMaxIdleConns,
		ConnMaxLifetime:  defaultConnMaxLifetime,
		ConnMaxIdleTime:  defaultConnMaxIdleTime,
		ConnectTimeout:   defaultConnectTimeout,
		StatementTimeout: defaultStatementTimeout,
	}
}

func (o PoolOptions) withDefaults() PoolOptions {
	def := DefaultPoolOptions()
	if o.MaxOpenConns <= 0 {
		o.MaxOpenConns = def.MaxOpenConns
	}
	if o.MaxIdleConns <= 0 {
		o.MaxIdleConns = def.MaxIdleConns
	}
	if o.ConnMaxLifetime <= 0 {
		o.ConnMaxLifetime = def.ConnMaxLifetime
	}
	if o.ConnMaxIdleTime <= 0 {
		o.ConnMaxIdleTime = def.ConnMaxIdleTime
	}
	if o.ConnectTimeout <= 0 {
		o.ConnectTimeout = def.ConnectTimeout
	}
	if o.StatementTimeout == "" {
		o.StatementTimeout = def.StatementTimeout
	}
	return o
}

// Open connects to PostgreSQL using default pool options.
// Requires an explicit database name in the URL.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	return OpenWithOptions(ctx, dsn, DefaultPoolOptions())
}

// OpenWithOptions connects to PostgreSQL with explicit pool settings.
func OpenWithOptions(ctx context.Context, dsn string, opts PoolOptions) (*sql.DB, error) {
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || len(u.Path) < 2 {
		return nil, errors.New("expected a PostgreSQL URL including a database name")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		// A parse error can contain credentials from the original DSN.
		return nil, errors.New("invalid PostgreSQL configuration")
	}
	opts = opts.withDefaults()
	cfg.ConnectTimeout = opts.ConnectTimeout
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = make(map[string]string)
	}
	if _, ok := cfg.RuntimeParams["statement_timeout"]; !ok && opts.StatementTimeout != "" {
		cfg.RuntimeParams["statement_timeout"] = opts.StatementTimeout
	}

	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(opts.MaxOpenConns)
	db.SetMaxIdleConns(opts.MaxIdleConns)
	db.SetConnMaxLifetime(opts.ConnMaxLifetime)
	db.SetConnMaxIdleTime(opts.ConnMaxIdleTime)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, &connectionError{cause: err}
	}
	return db, nil
}

// IsUniqueViolation reports whether err is a PostgreSQL unique constraint violation.
// When constraint is non-empty, it must also match pgErr.ConstraintName.
func IsUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != sqlStateUniqueViolation {
		return false
	}
	return constraint == "" || pgErr.ConstraintName == constraint
}

// IsForeignKeyViolation reports whether err is a PostgreSQL foreign key violation.
func IsForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == sqlStateForeignKeyViolation
}

// Driver messages may include the database, user and host. Keep the underlying
// error available to errors.Is and errors.As without printing the connection.
type connectionError struct{ cause error }

func (e *connectionError) Error() string {
	return "connect to PostgreSQL: " + logging.ErrorType(e.cause) + ", check REACT_DEMO_DATABASE_URL"
}

func (e *connectionError) Unwrap() error { return e.cause }
