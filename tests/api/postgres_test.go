package api_test

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/limnova/lim-tools-backend/internal/modules/projects/postgres"
	"github.com/limnova/lim-tools-backend/internal/platform/database"
	"github.com/limnova/lim-tools-backend/migrations"
)

func TestPostgres(t *testing.T) {
	dsn := os.Getenv("REACT_DEMO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set REACT_DEMO_TEST_DATABASE_URL to use a dedicated PostgreSQL test database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	admin, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "test_" + strings.ToLower(rand.Text())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.ExecContext(cleanup, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()

	// Set search_path on every pool connection. Never include public.
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := database.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var active string
	if err := db.QueryRowContext(ctx, "SELECT current_schema()").Scan(&active); err != nil || active != schema {
		t.Fatalf("test schema was not selected: %q, %v", active, err)
	}
	if err := migrations.Check(ctx, db); err == nil {
		t.Fatal("unmigrated schema accepted")
	}
	provider, err := migrations.New(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Check(ctx, db); err != nil {
		t.Fatal(err)
	}
	if results, err := provider.Up(ctx); err != nil || len(results) > 0 {
		t.Fatalf("reapplying migrations: %v, %v", results, err)
	}
	testProjects(t, postgres.New(db))
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Check(ctx, db); err == nil {
		t.Fatal("missing migration was not detected")
	}
}
