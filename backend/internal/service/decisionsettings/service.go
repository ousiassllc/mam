// Package decisionsettings reads and writes the decision model assignment (decision.json of the data directory),
// for the settings screen, the MCP tools and the Decision Model Adapter.
package decisionsettings

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/service/settingsfile"
)

// Config is the assignment as the screens and tools hold it.
type Config = decision.Config

// Route is the primary and fallback target of a role.
type Route = decision.Route

// Target is a provider and a model.
type Target = decision.Target

// Role is a job a decision model does.
type Role = decision.Role

// Roles lists the roles in display order.
func Roles() []Role { return decision.Roles() }

// Providers lists the providers in display order.
func Providers() []string { return decision.Providers() }

// FileName is the settings file in the data directory.
const FileName = "decision.json"

// InvalidError is an assignment that cannot be saved; Message is shown to the user and nothing was written.
type InvalidError struct{ Message string }

func (e *InvalidError) Error() string { return "invalid decision model assignment: " + e.Message }

// Service is the settings file. It is safe for concurrent use.
type Service struct{ path string }

// New returns a Service over the file at path.
func New(path string) *Service { return &Service{path: path} }

// Config is the saved assignment; no file is the zero Config (every role off).
func (s *Service) Config() (decision.Config, error) {
	var cfg decision.Config
	obj, err := settingsfile.Read(s.path)
	if err != nil {
		return cfg, err
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return cfg, fmt.Errorf("encode %s: %w", s.path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return decision.Config{}, fmt.Errorf("decode %s: %w", s.path, err)
	}
	return cfg, nil
}

// Update applies edit to the saved assignment, validates the result and writes it (*InvalidError when it cannot be used).
func (s *Service) Update(edit func(*decision.Config)) error {
	defer settingsfile.Lock(s.path)()
	cfg, err := s.Config()
	if err != nil {
		return &InvalidError{Message: "設定ファイル " + s.path + " を読み込めません。直すか削除してからやり直してください"}
	}
	edit(&cfg)
	if err := cfg.Validate(); err != nil {
		return &InvalidError{Message: err.Error()}
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var obj settingsfile.Object
	if err := json.Unmarshal(data, &obj); err != nil {
		return errors.Join(errors.New("encode decision settings"), err)
	}
	return settingsfile.Write(s.path, obj)
}
