package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const columns = "id, name, version, created_at, updated_at"

// Filter before applying the cursor and LIMIT. Unshared projects never enter a guest's page.
const visibleProjects = `
    SELECT p.id, p.name, p.version, p.created_at, p.updated_at,
           CASE WHEN $2 THEN 'owner' ELSE s.role END
    FROM projects p LEFT JOIN project_shares s ON s.project_id=p.id AND s.user_id=$1
    WHERE ($2 OR s.id IS NOT NULL)`

type scanner interface {
	Scan(...any) error
}

func scan(row scanner) (projects.Project, error) {
	var p projects.Project
	err := row.Scan(&p.ID, &p.Name, &p.Version, &p.CreatedAt, &p.UpdatedAt, &p.Access)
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
		"INSERT INTO projects (name) VALUES ($1) RETURNING "+columns+", 'owner'", name))
}

func (r *Repository) Get(ctx context.Context, id int64) (projects.Project, error) {
	actor := identity.From(ctx)
	return scan(r.db.QueryRowContext(ctx, visibleProjects+" AND p.id=$3", actor.UserID, actor.Owner, id))
}

func (r *Repository) List(ctx context.Context, after int64, limit int) ([]projects.Project, error) {
	actor := identity.From(ctx)
	rows, err := r.db.QueryContext(ctx, visibleProjects+" AND p.id>$3 ORDER BY p.id LIMIT $4", actor.UserID, actor.Owner, after, limit)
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
	actor := identity.From(ctx)
	p, err := scan(r.db.QueryRowContext(ctx, `
		UPDATE projects SET name = $3, version = version + 1, updated_at = statement_timestamp()
		WHERE id = $1 AND version = $2 AND ($4 OR EXISTS (
            SELECT 1 FROM project_shares
            WHERE project_id=$1 AND user_id=$5 AND role='editor' FOR SHARE
        )) RETURNING `+columns+", CASE WHEN $4 THEN 'owner' ELSE 'editor' END", id, version, name, actor.Owner, actor.UserID))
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

// Probe only the caller's visible rows to avoid disclosing private IDs.
func (r *Repository) missedWrite(ctx context.Context, id int64) error {
	p, err := r.Get(ctx, id)
	if err != nil {
		return err
	}
	if p.Access == "viewer" {
		return projects.ErrForbidden
	}
	return projects.ErrConflict
}
