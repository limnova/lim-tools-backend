package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
)

const shareColumns = "id, project_id, label, role, expires_at, user_id, accepted_at"

func scanShare(row scanner) (projects.Share, error) {
	var s projects.Share
	err := row.Scan(&s.ID, &s.ProjectID, &s.Label, &s.Role, &s.ExpiresAt, &s.UserID, &s.AcceptedAt)
	var pgErr *pgconn.PgError
	if errors.Is(err, sql.ErrNoRows) || (errors.As(err, &pgErr) && pgErr.Code == "23503") {
		return projects.Share{}, projects.ErrNotFound
	}
	return s, err
}

func (r *Repository) Invite(ctx context.Context, projectID int64, label, role string, hash []byte) (projects.Share, error) {
	return scanShare(r.db.QueryRowContext(ctx, `
        INSERT INTO project_shares(project_id,label,role,token_hash) VALUES($1,$2,$3,$4)
        RETURNING `+shareColumns, projectID, label, role, hash))
}

func (r *Repository) Shares(ctx context.Context, projectID int64) ([]projects.Share, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+shareColumns+" FROM project_shares WHERE project_id=$1 ORDER BY id DESC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []projects.Share{}
	for rows.Next() {
		s, err := scanShare(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, rows.Err()
}

func (r *Repository) ChangeRole(ctx context.Context, projectID, id int64, role string) (projects.Share, error) {
	return scanShare(r.db.QueryRowContext(ctx, `
        UPDATE project_shares SET role=$3 WHERE project_id=$1 AND id=$2
        RETURNING `+shareColumns, projectID, id, role))
}

func (r *Repository) Revoke(ctx context.Context, projectID, id int64) error {
	var deleted int64
	err := r.db.QueryRowContext(ctx, "DELETE FROM project_shares WHERE project_id=$1 AND id=$2 RETURNING id", projectID, id).Scan(&deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return projects.ErrNotFound
	}
	return err
}

func (r *Repository) Preview(ctx context.Context, hash []byte) (projects.InvitationPreview, error) {
	var result projects.InvitationPreview
	err := r.db.QueryRowContext(ctx, `
        SELECT p.name, s.role FROM project_shares s
        JOIN projects p ON p.id = s.project_id
        WHERE s.token_hash = $1 AND s.user_id IS NULL AND s.expires_at > statement_timestamp()`, hash).
		Scan(&result.Name, &result.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return projects.InvitationPreview{}, projects.ErrInvitation
	}
	return result, err
}

// Claim and erase the secret in one conditional update. A racing second claim
// cannot match the row after the first transaction commits.
func (r *Repository) Accept(ctx context.Context, hash []byte, userID string) (int64, error) {
	var projectID int64
	err := r.db.QueryRowContext(ctx, `
        UPDATE project_shares SET user_id=$2,accepted_at=statement_timestamp(),token_hash=NULL
        WHERE token_hash=$1 AND user_id IS NULL AND expires_at>statement_timestamp()
        RETURNING project_id`, hash, userID).Scan(&projectID)
	var pgErr *pgconn.PgError
	if errors.Is(err, sql.ErrNoRows) {
		return 0, projects.ErrInvitation
	}
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return 0, projects.ErrAlreadyShared
	}
	return projectID, err
}
