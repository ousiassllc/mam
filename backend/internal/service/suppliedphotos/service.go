// Package suppliedphotos manages how a Project treats the photos the client supplied (spec/spec.md §10.2): the settings screen
// and the MCP tools go through this one Service.
package suppliedphotos

import (
	"context"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/suppliedrepo"
)

var (
	// ErrNotFound means the Project does not exist.
	ErrNotFound = errors.New("suppliedphotos: not found")
	// ErrInvalidMode means the mode is not one of supplied.Modes.
	ErrInvalidMode = errors.New("支給写真の扱いが正しくありません")
)

// Service reads and changes the mode of a Project.
type Service struct {
	repo     *suppliedrepo.Repository
	announce func(ctx context.Context, projectID, content string)
}

// New returns a Service over db; announce records a change in the thread of the Project.
func New(db *repository.DB, announce func(ctx context.Context, projectID, content string)) *Service {
	return &Service{repo: suppliedrepo.New(db), announce: announce}
}

// Mode is the mode of the Project.
func (s *Service) Mode(ctx context.Context, projectID string) (supplied.Mode, error) {
	m, err := s.repo.Mode(ctx, projectID)
	return m, notFound(err)
}

// SetMode changes the mode; it applies from the next Reference Pack on. The change is recorded in the thread.
func (s *Service) SetMode(ctx context.Context, projectID string, m supplied.Mode) error {
	if !m.Valid() {
		return ErrInvalidMode
	}
	if err := s.repo.SetMode(ctx, projectID, m); err != nil {
		return notFound(err)
	}
	s.announce(ctx, projectID, fmt.Sprintf("支給写真の扱いを%sにしました。次に作る Reference Pack から、%s", m.Label(), m.Description()))
	return nil
}

func notFound(err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return ErrNotFound
	}
	return err
}
