package projects

import (
	"context"
	"crypto/rand"
	"crypto/sha256"

	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

func (s *Service) Invite(ctx context.Context, actor identity.Actor, projectID int64, label string, role ShareRole) (Invitation, error) {
	if !actor.Owner {
		return Invitation{}, ErrForbidden
	}
	normalizedLabel, err := normalizeLabel(label)
	if err != nil {
		return Invitation{}, err
	}
	normalizedRole, err := normalizeRole(role, RoleViewer)
	if err != nil {
		return Invitation{}, err
	}
	token := rand.Text()
	hash := sha256.Sum256([]byte(token))
	share, err := s.repo.CreateShare(ctx, projectID, normalizedLabel, normalizedRole, hash[:])
	if err != nil {
		return Invitation{}, err
	}
	return Invitation{Share: share, Token: token}, nil
}

func (s *Service) ListShares(ctx context.Context, actor identity.Actor, projectID int64) ([]Share, error) {
	if !actor.Owner {
		return nil, ErrForbidden
	}
	return s.repo.ListShares(ctx, projectID)
}

func (s *Service) ChangeShareRole(ctx context.Context, actor identity.Actor, projectID, shareID int64, role ShareRole) (Share, error) {
	if !actor.Owner {
		return Share{}, ErrForbidden
	}
	normalizedRole, err := normalizeRole(role, "")
	if err != nil {
		return Share{}, err
	}
	return s.repo.UpdateShareRole(ctx, projectID, shareID, normalizedRole)
}

func (s *Service) RevokeShare(ctx context.Context, actor identity.Actor, projectID, shareID int64) error {
	if !actor.Owner {
		return ErrForbidden
	}
	return s.repo.DeleteShare(ctx, projectID, shareID)
}

func requireGuestActor(actor identity.Actor) error {
	if actor.Owner || actor.UserID == "" {
		return ErrForbidden
	}
	return nil
}

func (s *Service) PreviewInvitation(ctx context.Context, actor identity.Actor, token string) (InvitationPreview, error) {
	if err := requireGuestActor(actor); err != nil {
		return InvitationPreview{}, err
	}
	hash, err := hashToken(token)
	if err != nil {
		return InvitationPreview{}, err
	}
	return s.repo.PreviewInvitation(ctx, hash)
}

func (s *Service) AcceptInvitation(ctx context.Context, actor identity.Actor, token string) (int64, error) {
	if err := requireGuestActor(actor); err != nil {
		return 0, err
	}
	hash, err := hashToken(token)
	if err != nil {
		return 0, err
	}
	return s.repo.AcceptInvitation(ctx, hash, actor.UserID)
}
