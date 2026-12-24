// Package healthcheck reports whether the app's dependencies are usable.
package healthcheck

import "context"

// Pinger is satisfied by repository.DB.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Status is the result of a health check.
type Status struct {
	OK       bool
	Database string
}

// Service checks the dependencies.
type Service struct {
	db Pinger
}

// New returns a Service checking db.
func New(db Pinger) *Service { return &Service{db: db} }

// Check pings the database.
func (s *Service) Check(ctx context.Context) Status {
	if err := s.db.Ping(ctx); err != nil {
		return Status{OK: false, Database: "unavailable"}
	}
	return Status{OK: true, Database: "ok"}
}
