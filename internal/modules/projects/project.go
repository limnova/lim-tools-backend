// Package projects owns the business rules and persistence contract for projects.
package projects

import (
	"context"
	"errors"
	"time"

	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

const (
	MaxNameLength    = 100
	MaxLabelLength   = 40
	MaxTokenLength   = 128
	DefaultPageLimit = 20
	MaxPageLimit     = 100
)

type Access string

const (
	AccessOwner  Access = "owner"
	AccessEditor Access = "editor"
	AccessViewer Access = "viewer"
)

type ShareRole string

const (
	RoleViewer ShareRole = "viewer"
	RoleEditor ShareRole = "editor"
)

func (r ShareRole) Valid() bool {
	return r == RoleViewer || r == RoleEditor
}

var (
	ErrNotFound          = errors.New("project not found")
	ErrNameTaken         = errors.New("project name already in use")
	ErrConflict          = errors.New("project version changed")
	ErrInvalidName       = errors.New("invalid project name")
	ErrInvalidPage       = errors.New("invalid project page")
	ErrForbidden         = errors.New("access denied")
	ErrInvalidShareLabel = errors.New("invalid share label")
	ErrInvalidShareRole  = errors.New("invalid share role")
	ErrInvitation        = errors.New("invitation unavailable")
	ErrAlreadyShared     = errors.New("user already has access")
)

type Project struct {
	Access    Access    `json:"access"`
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Page struct {
	Items     []Project `json:"items"`
	NextAfter int64     `json:"nextAfter,omitempty"`
}

type Share struct {
	ID         int64      `json:"id"`
	ProjectID  int64      `json:"projectId"`
	Label      string     `json:"label"`
	Role       ShareRole  `json:"role"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	Expired    bool       `json:"expired"`
	UserID     *string    `json:"userId,omitempty"`
	AcceptedAt *time.Time `json:"acceptedAt,omitempty"`
}

type Invitation struct {
	Share Share  `json:"share"`
	Token string `json:"token"`
}

// InvitationPreview discloses only the project name and granted role.
// The owner's private label and other invitees are never disclosed.
type InvitationPreview struct {
	Name string    `json:"name"`
	Role ShareRole `json:"role"`
}

// Repository defines the persistence contract for projects and their shares.
// Implementations must enforce unique project names, check versions atomically
// on writes, filter List/Get by actor before pagination, and verify edit access
// atomically during Rename. List returns rows in ascending ID order after cursor.
type Repository interface {
	ShareRepository
	Create(ctx context.Context, name string) (Project, error)
	Get(ctx context.Context, actor identity.Actor, id int64) (Project, error)
	List(ctx context.Context, actor identity.Actor, after int64, limit int) ([]Project, error)
	Rename(ctx context.Context, actor identity.Actor, id, version int64, name string) (Project, error)
	Delete(ctx context.Context, id, version int64) error
}

type ShareRepository interface {
	CreateShare(ctx context.Context, projectID int64, label string, role ShareRole, tokenHash []byte) (Share, error)
	ListShares(ctx context.Context, projectID int64) ([]Share, error)
	UpdateShareRole(ctx context.Context, projectID, shareID int64, role ShareRole) (Share, error)
	DeleteShare(ctx context.Context, projectID, shareID int64) error
	PreviewInvitation(ctx context.Context, tokenHash []byte) (InvitationPreview, error)
	AcceptInvitation(ctx context.Context, tokenHash []byte, userID string) (int64, error)
}
