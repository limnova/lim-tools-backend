package projects

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

var (
	ErrForbidden     = errors.New("access denied")
	ErrInvalidShare  = errors.New("invalid project share")
	ErrInvitation    = errors.New("invitation unavailable")
	ErrAlreadyShared = errors.New("user already has access")
)

type Share struct {
	ID         int64      `json:"id"`
	ProjectID  int64      `json:"projectId"`
	Label      string     `json:"label"`
	Role       string     `json:"role"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	UserID     *string    `json:"userId,omitempty"`
	AcceptedAt *time.Time `json:"acceptedAt,omitempty"`
}

type Invitation struct {
	Share Share  `json:"share"`
	Token string `json:"token"`
}

// The owner's private label and other invitees are never disclosed.
type InvitationPreview struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type ShareRepository interface {
	Invite(context.Context, int64, string, string, []byte) (Share, error)
	Shares(context.Context, int64) ([]Share, error)
	ChangeRole(context.Context, int64, int64, string) (Share, error)
	Revoke(context.Context, int64, int64) error
	Preview(context.Context, []byte) (InvitationPreview, error)
	Accept(context.Context, []byte, string) (int64, error)
}

func validRole(role string) bool { return role == "viewer" || role == "editor" }

func (s *Service) Invite(ctx context.Context, projectID int64, label, role string) (Invitation, error) {
	if !identity.From(ctx).Owner {
		return Invitation{}, ErrForbidden
	}
	label = strings.TrimSpace(label)
	if role == "" {
		role = "viewer"
	}
	if !validRole(role) || label == "" || utf8.RuneCountInString(label) > 40 || strings.ContainsRune(label, 0) {
		return Invitation{}, ErrInvalidShare
	}
	token := rand.Text()
	hash := sha256.Sum256([]byte(token))
	share, err := s.repo.Invite(ctx, projectID, label, role, hash[:])
	if err != nil {
		return Invitation{}, err
	}
	return Invitation{Share: share, Token: token}, nil
}

func (s *Service) Shares(ctx context.Context, projectID int64) ([]Share, error) {
	if !identity.From(ctx).Owner {
		return nil, ErrForbidden
	}
	if _, err := s.repo.Get(ctx, projectID); err != nil {
		return nil, err
	}
	return s.repo.Shares(ctx, projectID)
}

func (s *Service) ChangeRole(ctx context.Context, projectID, id int64, role string) (Share, error) {
	if !identity.From(ctx).Owner {
		return Share{}, ErrForbidden
	}
	if !validRole(role) {
		return Share{}, ErrInvalidShare
	}
	return s.repo.ChangeRole(ctx, projectID, id, role)
}

func (s *Service) Revoke(ctx context.Context, projectID, id int64) error {
	if !identity.From(ctx).Owner {
		return ErrForbidden
	}
	return s.repo.Revoke(ctx, projectID, id)
}

func invitationHash(ctx context.Context, token string) ([]byte, error) {
	actor := identity.From(ctx)
	if actor.Owner || actor.UserID == "" {
		return nil, ErrForbidden
	}
	if token == "" || len(token) > 128 {
		return nil, ErrInvitation
	}
	hash := sha256.Sum256([]byte(token))
	return hash[:], nil
}

func (s *Service) Preview(ctx context.Context, token string) (InvitationPreview, error) {
	hash, err := invitationHash(ctx, token)
	if err != nil {
		return InvitationPreview{}, err
	}
	return s.repo.Preview(ctx, hash)
}

func (s *Service) Accept(ctx context.Context, token string) (int64, error) {
	hash, err := invitationHash(ctx, token)
	if err != nil {
		return 0, err
	}
	return s.repo.Accept(ctx, hash, identity.From(ctx).UserID)
}
