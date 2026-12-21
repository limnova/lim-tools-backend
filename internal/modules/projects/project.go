// Package projects owns the business rules and persistence contract for projects.
package projects

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound    = errors.New("project not found")
	ErrNameTaken   = errors.New("project name already in use")
	ErrConflict    = errors.New("project version changed")
	ErrInvalidName = errors.New("invalid project name")
	ErrInvalidPage = errors.New("invalid project page")
)

type Project struct {
	Access    string    `json:"access"`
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

// Repository implementations must enforce unique names and check versions
// atomically with writes. List and Get must filter by the context's actor before
// pagination. Rename must verify the actor's edit access in the write itself.
// List returns rows in ascending ID order, excluding after.
type Repository interface {
	ShareRepository
	Create(ctx context.Context, name string) (Project, error)
	Get(ctx context.Context, id int64) (Project, error)
	List(ctx context.Context, after int64, limit int) ([]Project, error)
	Rename(ctx context.Context, id, version int64, name string) (Project, error)
	Delete(ctx context.Context, id, version int64) error
}
