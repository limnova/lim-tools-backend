package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
)

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const columns = "id, name, version, created_at, updated_at"

type scanner interface {
	Scan(...any) error
}

func scan(row scanner) (projects.Project, error) {
	var p projects.Project
	err := row.Scan(&p.ID, &p.Name, &p.Version, &p.CreatedAt, &p.UpdatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "projects_name_key" {
		return projects.Project{}, projects.ErrNameTaken
	}
	if errors.Is(err, sql.ErrNoRows) {
		return projects.Project{}, projects.ErrNotFound
	}
	p.CreatedAt = p.CreatedAt.UTC()
	p.UpdatedAt = p.UpdatedAt.UTC()
	return p, err
}

func (r *Repository) Create(ctx context.Context, name string) (projects.Project, error) {
	return scan(r.db.QueryRowContext(ctx,
		"INSERT INTO projects (name) VALUES ($1) RETURNING "+columns, name))
}

func (r *Repository) Get(ctx context.Context, id int64) (projects.Project, error) {
	return scan(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM projects WHERE id = $1", id))
}

func (r *Repository) List(ctx context.Context, after int64, limit int) ([]projects.Project, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+" FROM projects WHERE id > $1 ORDER BY id LIMIT $2", after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]projects.Project, 0, limit)
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (r *Repository) Rename(ctx context.Context, id, version int64, name string) (projects.Project, error) {
	p, err := scan(r.db.QueryRowContext(ctx, `
		UPDATE projects SET name = $3, version = version + 1, updated_at = statement_timestamp()
		WHERE id = $1 AND version = $2 RETURNING `+columns, id, version, name))
	if errors.Is(err, projects.ErrNotFound) {
		return projects.Project{}, r.missedWrite(ctx, id)
	}
	return p, err
}

func (r *Repository) Delete(ctx context.Context, id, version int64) error {
	var deletedID int64
	err := r.db.QueryRowContext(ctx,
		"DELETE FROM projects WHERE id = $1 AND version = $2 RETURNING id", id, version).Scan(&deletedID)
	if errors.Is(err, sql.ErrNoRows) {
		return r.missedWrite(ctx, id)
	}
	return err
}

// The write itself checks the version atomically. A second read is only
// needed on failure to distinguish a missing project from a stale version.
func (r *Repository) missedWrite(ctx context.Context, id int64) error {
	var exists bool
	if err := r.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT FROM projects WHERE id = $1)", id).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return projects.ErrConflict
	}
	return projects.ErrNotFound
}
