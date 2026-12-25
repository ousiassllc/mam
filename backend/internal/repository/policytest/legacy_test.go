// Package policytest holds tests of repository.PolicyRepository (package repository is over its line limit).
package policytest

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
)

// A time limit stored by an older version (#1301) no longer cuts a job off.
func TestAStoredOldTimeLimitReadsAsNoCeiling(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	id := domain.NewID()
	require.NoError(t, repository.NewProjectRepository(db).Create(ctx, repository.NewProject{Project: domain.Project{
		ID: id, State: domain.StatePlanning, Mode: domain.ModeAuto, ConfirmationLevel: domain.ConfirmKeyCheck,
		ProductionTemplate: domain.TemplateProductCM, QualityPolicy: domain.QualityBalanced,
	}}))
	require.NoError(t, db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO project_policy (project_id, max_generation_seconds) VALUES (?, 300)`, id)
		return err
	}))

	got, err := repository.NewPolicyRepository(db).Get(ctx, id)

	require.NoError(t, err)
	assert.Nil(t, got.Limits.MaxGenerationSeconds)
	assert.Zero(t, got.Effective().MaxGenerationTime)
}
