package projects

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func normalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 100 || strings.ContainsRune(name, 0) {
		return "", ErrInvalidName
	}
	return name, nil
}

func (s *Service) Create(ctx context.Context, name string) (Project, error) {
	if !identity.From(ctx).Owner {
		return Project{}, ErrForbidden
	}
	name, err := normalizeName(name)
	if err != nil {
		return Project{}, err
	}
	return s.repo.Create(ctx, name)
}

func (s *Service) Get(ctx context.Context, id int64) (Project, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) List(ctx context.Context, after int64, limit int) (Page, error) {
	if after < 0 || limit < 1 || limit > 100 {
		return Page{}, ErrInvalidPage
	}
	// Fetch one extra row so the client never needs a count query.
	items, err := s.repo.List(ctx, after, limit+1)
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

func (s *Service) Rename(ctx context.Context, id, version int64, name string) (Project, error) {
	name, err := normalizeName(name)
	if err != nil {
		return Project{}, err
	}
	return s.repo.Rename(ctx, id, version, name)
}

func (s *Service) Delete(ctx context.Context, id, version int64) error {
	if !identity.From(ctx).Owner {
		return ErrForbidden
	}
	return s.repo.Delete(ctx, id, version)
}
