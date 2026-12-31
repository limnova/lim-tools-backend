package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/database"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

const constraintProjectsName = "projects_name_key"

const (
	projectColumns = "id, name, version, created_at, updated_at"

	insertProjectSQL = `
		INSERT INTO projects (name)
		VALUES ($1)
		RETURNING id, name, version, created_at, updated_at, 'owner'`

	getOwnerProjectSQL = `
		SELECT id, name, version, created_at, updated_at, 'owner'
		FROM projects
		WHERE id = $1`

	// Driven directly by the partial index project_shares_member(user_id, project_id).
	getGuestProjectSQL = `
		SELECT p.id, p.name, p.version, p.created_at, p.updated_at, s.role
		FROM project_shares s
		JOIN projects p ON p.id = s.project_id
		WHERE s.user_id = $1 AND s.project_id = $2`

	listOwnerProjectsSQL = `
		SELECT id, name, version, created_at, updated_at, 'owner'
		FROM projects
		WHERE id > $1
		ORDER BY id
		LIMIT $2`

	// Uses project_shares_member(user_id, project_id) in index order without scanning unshared projects.
	listGuestProjectsSQL = `
		SELECT p.id, p.name, p.version, p.created_at, p.updated_at, s.role
		FROM project_shares s
		JOIN projects p ON p.id = s.project_id
		WHERE s.user_id = $1 AND s.project_id > $2
		ORDER BY s.project_id
		LIMIT $3`

	renameOwnerProjectSQL = `
		UPDATE projects
		SET name = $3, version = version + 1, updated_at = statement_timestamp()
		WHERE id = $1 AND version = $2
		RETURNING ` + projectColumns + `, 'owner'`

	renameGuestProjectSQL = `
		UPDATE projects
		SET name = $3, version = version + 1, updated_at = statement_timestamp()
		WHERE id = $1 AND version = $2 AND EXISTS (
			SELECT 1 FROM project_shares
			WHERE project_id = $1 AND user_id = $4 AND role = 'editor'
			FOR SHARE
		)
		RETURNING ` + projectColumns + `, 'editor'`

	deleteProjectSQL = `
		DELETE FROM projects
		WHERE id = $1 AND version = $2
		RETURNING id`
)

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

type scanner interface {
	Scan(...any) error
}

func scanProject(row scanner) (projects.Project, error) {
	var p projects.Project
	err := row.Scan(&p.ID, &p.Name, &p.Version, &p.CreatedAt, &p.UpdatedAt, &p.Access)
	if database.IsUniqueViolation(err, constraintProjectsName) {
		return projects.Project{}, projects.ErrNameTaken
	}
	if errors.Is(err, sql.ErrNoRows) {
		return projects.Project{}, projects.ErrNotFound
	}
	if err != nil {
		return projects.Project{}, err
	}
	p.CreatedAt = p.CreatedAt.UTC()
	p.UpdatedAt = p.UpdatedAt.UTC()
	return p, nil
}

func (r *Repository) Create(ctx context.Context, name string) (projects.Project, error) {
	return scanProject(r.db.QueryRowContext(ctx, insertProjectSQL, name))
}

func (r *Repository) Get(ctx context.Context, actor identity.Actor, id int64) (projects.Project, error) {
	if actor.Owner {
		return scanProject(r.db.QueryRowContext(ctx, getOwnerProjectSQL, id))
	}
	return scanProject(r.db.QueryRowContext(ctx, getGuestProjectSQL, actor.UserID, id))
}

func (r *Repository) List(ctx context.Context, actor identity.Actor, after int64, limit int) ([]projects.Project, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if actor.Owner {
		rows, err = r.db.QueryContext(ctx, listOwnerProjectsSQL, after, limit)
	} else {
		rows, err = r.db.QueryContext(ctx, listGuestProjectsSQL, actor.UserID, after, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]projects.Project, 0, limit)
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (r *Repository) Rename(ctx context.Context, actor identity.Actor, id, version int64, name string) (projects.Project, error) {
	var row *sql.Row
	if actor.Owner {
		row = r.db.QueryRowContext(ctx, renameOwnerProjectSQL, id, version, name)
	} else {
		row = r.db.QueryRowContext(ctx, renameGuestProjectSQL, id, version, name, actor.UserID)
	}
	p, err := scanProject(row)
	if errors.Is(err, projects.ErrNotFound) {
		return projects.Project{}, r.diagnoseMissedRename(ctx, actor, id)
	}
	return p, err
}

func (r *Repository) Delete(ctx context.Context, id, version int64) error {
	var deletedID int64
	err := r.db.QueryRowContext(ctx, deleteProjectSQL, id, version).Scan(&deletedID)
	if errors.Is(err, sql.ErrNoRows) {
		return r.diagnoseMissedDelete(ctx, id)
	}
	return err
}

// Probe only the caller's visible rows to avoid disclosing private IDs.
func (r *Repository) diagnoseMissedRename(ctx context.Context, actor identity.Actor, id int64) error {
	p, err := r.Get(ctx, actor, id)
	if err != nil {
		return err
	}
	if p.Access == projects.AccessViewer {
		return projects.ErrForbidden
	}
	return projects.ErrConflict
}

func (r *Repository) diagnoseMissedDelete(ctx context.Context, id int64) error {
	var exists bool
	err := r.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM projects WHERE id = $1)", id).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return projects.ErrNotFound
	}
	return projects.ErrConflict
}
