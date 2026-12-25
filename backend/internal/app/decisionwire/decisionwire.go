// Package decisionwire builds the decision models of the app: the ones assigned per role and the Jev client of the
// Repair Agent's shadow run.
package decisionwire

import (
	"log/slog"
	"path/filepath"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/jev"
	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/decisionsettings"
)

// Settings is the assignment of the roles in the data directory (decision.json).
func Settings(dataDir string) *decisionsettings.Service {
	return decisionsettings.New(filepath.Join(dataDir, decisionsettings.FileName))
}

// New returns the client of the decision models (every role is off until one is assigned) and the Jev shadow
// client, which works once a TypeSafe API key is stored (credential provider "typesafe").
func New(dataDir, jevConfigPath string, keys credential.Store, vlm decision.VLM, db *repository.DB, logger *slog.Logger) (*decision.Client, *jev.Client, error) {
	cfg, err := jev.LoadConfig(jevConfigPath)
	if err != nil {
		return nil, nil, err
	}
	shadow, err := jev.New(cfg, keys, nil)
	if err != nil {
		return nil, nil, err
	}
	decisions := decision.New(decision.Deps{
		Config: Settings(dataDir).Config, Keys: keys, VLM: vlm, Ledger: repository.NewGenerationRepository(db), Logger: logger,
	})
	return decisions, shadow, nil
}
