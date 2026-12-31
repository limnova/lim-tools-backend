package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/database"
)

const constraintShareMember = "project_shares_project_id_user_id_key"

const (
	shareReturning = `
		id, project_id, label, role, expires_at,
		(user_id IS NULL AND expires_at <= statement_timestamp()) AS expired,
		user_id, accepted_at`

	insertShareSQL = `
		INSERT INTO project_shares (project_id, label, role, token_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING ` + shareReturning

	// Single round-trip checks project existence and fetches all shares in one snapshot.
	listSharesSQL = `
		SELECT s.id, s.project_id, s.label, s.role, s.expires_at,
		       (s.user_id IS NULL AND s.expires_at <= statement_timestamp()) AS expired,
		       s.user_id, s.accepted_at
		FROM projects p
		LEFT JOIN project_shares s ON s.project_id = p.id
		WHERE p.id = $1
		ORDER BY s.id DESC`

	updateShareRoleSQL = `
		UPDATE project_shares
		SET role = $3
		WHERE project_id = $1 AND id = $2
		RETURNING ` + shareReturning

	deleteShareSQL = `
		DELETE FROM project_shares
		WHERE project_id = $1 AND id = $2
		RETURNING id`

	previewInvitationSQL = `
		SELECT p.name, s.role
		FROM project_shares s
		JOIN projects p ON p.id = s.project_id
		WHERE s.token_hash = $1
		  AND s.user_id IS NULL
		  AND s.expires_at > statement_timestamp()`

	// Claim and erase the secret in one conditional update. A racing second claim
	// cannot match the row after the first transaction commits.
	acceptInvitationSQL = `
		UPDATE project_shares
		SET user_id = $2, accepted_at = statement_timestamp(), token_hash = NULL
		WHERE token_hash = $1
		  AND user_id IS NULL
		  AND expires_at > statement_timestamp()
		RETURNING project_id`
)

func toUTCPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC()
	return &utc
}

func scanShare(row scanner) (projects.Share, error) {
	var s projects.Share
	err := row.Scan(&s.ID, &s.ProjectID, &s.Label, &s.Role, &s.ExpiresAt, &s.Expired, &s.UserID, &s.AcceptedAt)
	if errors.Is(err, sql.ErrNoRows) || database.IsForeignKeyViolation(err) {
		return projects.Share{}, projects.ErrNotFound
	}
	if err != nil {
		return projects.Share{}, err
	}
	s.ExpiresAt = s.ExpiresAt.UTC()
	s.AcceptedAt = toUTCPtr(s.AcceptedAt)
	return s, nil
}

func (r *Repository) CreateShare(ctx context.Context, projectID int64, label string, role projects.ShareRole, tokenHash []byte) (projects.Share, error) {
	return scanShare(r.db.QueryRowContext(ctx, insertShareSQL, projectID, label, role, tokenHash))
}

func (r *Repository) ListShares(ctx context.Context, projectID int64) ([]projects.Share, error) {
	rows, err := r.db.QueryContext(ctx, listSharesSQL, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []projects.Share{}
	projectFound := false
	for rows.Next() {
		projectFound = true
		var (
			id         sql.NullInt64
			pid        sql.NullInt64
			label      sql.NullString
			role       sql.NullString
			expiresAt  sql.NullTime
			expired    sql.NullBool
			userID     *string
			acceptedAt *time.Time
		)
		if err := rows.Scan(&id, &pid, &label, &role, &expiresAt, &expired, &userID, &acceptedAt); err != nil {
			return nil, err
		}
		if !id.Valid {
			continue
		}
		items = append(items, projects.Share{
			ID:         id.Int64,
			ProjectID:  pid.Int64,
			Label:      label.String,
			Role:       projects.ShareRole(role.String),
			ExpiresAt:  expiresAt.Time.UTC(),
			Expired:    expired.Bool,
			UserID:     userID,
			AcceptedAt: toUTCPtr(acceptedAt),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !projectFound {
		return nil, projects.ErrNotFound
	}
	return items, nil
}

func (r *Repository) UpdateShareRole(ctx context.Context, projectID, shareID int64, role projects.ShareRole) (projects.Share, error) {
	return scanShare(r.db.QueryRowContext(ctx, updateShareRoleSQL, projectID, shareID, role))
}

func (r *Repository) DeleteShare(ctx context.Context, projectID, shareID int64) error {
	var deleted int64
	err := r.db.QueryRowContext(ctx, deleteShareSQL, projectID, shareID).Scan(&deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return projects.ErrNotFound
	}
	return err
}

func (r *Repository) PreviewInvitation(ctx context.Context, tokenHash []byte) (projects.InvitationPreview, error) {
	var result projects.InvitationPreview
	err := r.db.QueryRowContext(ctx, previewInvitationSQL, tokenHash).Scan(&result.Name, &result.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return projects.InvitationPreview{}, projects.ErrInvitation
	}
	return result, err
}

func (r *Repository) AcceptInvitation(ctx context.Context, tokenHash []byte, userID string) (int64, error) {
	var projectID int64
	err := r.db.QueryRowContext(ctx, acceptInvitationSQL, tokenHash, userID).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, projects.ErrInvitation
	}
	if database.IsUniqueViolation(err, constraintShareMember) {
		return 0, projects.ErrAlreadyShared
	}
	return projectID, err
}
