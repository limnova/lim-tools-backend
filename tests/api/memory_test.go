package api_test

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

type memoryRepo struct {
	projects.ShareRepository
	mu     sync.RWMutex
	lastID int64
	rows   []projects.Project // sorted by ID
	names  map[string]int64
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{names: make(map[string]int64)}
}

func (r *memoryRepo) index(id int64) (int, bool) {
	return slices.BinarySearchFunc(r.rows, id, func(p projects.Project, id int64) int {
		return cmp.Compare(p.ID, id)
	})
}

func (r *memoryRepo) Create(ctx context.Context, name string) (projects.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return projects.Project{}, err
	}
	if _, exists := r.names[name]; exists {
		return projects.Project{}, projects.ErrNameTaken
	}
	r.lastID++
	now := time.Now().UTC()
	p := projects.Project{
		Access:    projects.AccessOwner,
		ID:        r.lastID,
		Name:      name,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	r.rows = append(r.rows, p)
	r.names[name] = p.ID
	return p, nil
}

func (r *memoryRepo) Get(ctx context.Context, actor identity.Actor, id int64) (projects.Project, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return projects.Project{}, err
	}
	if !actor.Owner {
		return projects.Project{}, projects.ErrNotFound
	}
	i, found := r.index(id)
	if !found {
		return projects.Project{}, projects.ErrNotFound
	}
	return r.rows[i], nil
}

func (r *memoryRepo) List(ctx context.Context, actor identity.Actor, after int64, limit int) ([]projects.Project, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !actor.Owner {
		return []projects.Project{}, nil
	}
	start, found := r.index(after)
	if found {
		start++
	}
	end := min(start+limit, len(r.rows))
	return append([]projects.Project{}, r.rows[start:end]...), nil
}

func (r *memoryRepo) writable(id, version int64) (int, error) {
	i, found := r.index(id)
	if !found {
		return 0, projects.ErrNotFound
	}
	if r.rows[i].Version != version {
		return 0, projects.ErrConflict
	}
	return i, nil
}

func (r *memoryRepo) Rename(ctx context.Context, actor identity.Actor, id, version int64, name string) (projects.Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return projects.Project{}, err
	}
	if !actor.Owner {
		return projects.Project{}, projects.ErrNotFound
	}
	i, err := r.writable(id, version)
	if err != nil {
		return projects.Project{}, err
	}
	if other, exists := r.names[name]; exists && other != id {
		return projects.Project{}, projects.ErrNameTaken
	}
	p := &r.rows[i]
	delete(r.names, p.Name)
	p.Name = name
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	r.names[name] = id
	return *p, nil
}

func (r *memoryRepo) Delete(ctx context.Context, id, version int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	i, err := r.writable(id, version)
	if err != nil {
		return err
	}
	delete(r.names, r.rows[i].Name)
	r.rows = slices.Delete(r.rows, i, i+1)
	return nil
}
