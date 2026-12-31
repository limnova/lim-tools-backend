package projects

import (
	"context"

	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, actor identity.Actor, name string) (Project, error) {
	if !actor.Owner {
		return Project{}, ErrForbidden
	}
	normalized, err := normalizeName(name)
	if err != nil {
		return Project{}, err
	}
	return s.repo.Create(ctx, normalized)
}

func (s *Service) Get(ctx context.Context, actor identity.Actor, id int64) (Project, error) {
	return s.repo.Get(ctx, actor, id)
}

func (s *Service) List(ctx context.Context, actor identity.Actor, after int64, limit int) (Page, error) {
	if after < 0 || limit < 1 || limit > MaxPageLimit {
		return Page{}, ErrInvalidPage
	}
	// Fetch one extra row to determine whether another page exists without a COUNT query.
	items, err := s.repo.List(ctx, actor, after, limit+1)
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		page.NextAfter = items[limit-1].ID
	}
	return page, nil
}

func (s *Service) Rename(ctx context.Context, actor identity.Actor, id, version int64, name string) (Project, error) {
	normalized, err := normalizeName(name)
	if err != nil {
		return Project{}, err
	}
	return s.repo.Rename(ctx, actor, id, version, normalized)
}

func (s *Service) Delete(ctx context.Context, actor identity.Actor, id, version int64) error {
	if !actor.Owner {
		return ErrForbidden
	}
	return s.repo.Delete(ctx, id, version)
}
