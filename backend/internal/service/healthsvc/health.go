// Package healthsvc reports whether the app's dependencies are usable. It is a package of its own because package service is at its size
// limit.
package healthsvc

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

// Service reports whether the app's dependencies are usable.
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
