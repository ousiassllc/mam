package variantrepo_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
)

func TestRepository_AVariantGetsOneProjectWithItsOwnScriptAndIsConfirmedOnce(t *testing.T) {
	db, ctx := testdb.Open(t), context.Background()
	projects, plans, repo := repository.NewProjectRepository(db), repository.NewPlanRepository(db), variantrepo.New(db)
	source := domain.NewID()
	require.NoError(t, projects.Create(ctx, repository.NewProject{Project: domain.Project{
		ID: source, State: domain.StateDraft, Mode: domain.ModeAuto, ConfirmationLevel: domain.ConfirmKeyCheck,
		ProductionTemplate: domain.TemplateDrama, QualityPolicy: domain.QualityFast,
	}, Brief: domain.Brief{Subject: "猫"}}))

	_, err := repo.LatestSet(ctx, source)
	require.ErrorIs(t, err, repository.ErrNotFound)
	doc := domain.ScriptDoc{Concept: domain.Concept{Title: "B 案"}}
	_, err = repo.CreateSet(ctx, source, []variantrepo.Pattern{{Angle: "a", Hook: "h"}, {Angle: "b", Hook: "i", Intent: "w", Doc: doc}})
	require.NoError(t, err)
	set, err := repo.LatestSet(ctx, source)
	require.NoError(t, err)
	require.Len(t, set.Variants, 2)
	chosen := set.Variants[1]
	assert.Equal(t, "B", chosen.Label())
	assert.Equal(t, doc, chosen.Doc)

	require.NoError(t, repo.Confirm(ctx, chosen.ID, nil))
	child, err := repo.CreateChild(ctx, chosen.ID, "notice")
	require.NoError(t, err)
	again, err := repo.CreateChild(ctx, chosen.ID, "notice")
	require.NoError(t, err)
	assert.Equal(t, child, again)

	p, err := projects.Get(ctx, child)
	require.NoError(t, err)
	assert.Equal(t, domain.StateVisualDesign, p.State)
	assert.Equal(t, domain.ConfirmKeyCheck, p.ConfirmationLevel)
	assert.Equal(t, domain.QualityFast, p.QualityPolicy)
	script, err := plans.LatestScript(ctx, child)
	require.NoError(t, err)
	assert.Equal(t, doc, script.Doc)

	got, from, err := repo.ByChild(ctx, child)
	require.NoError(t, err)
	assert.Equal(t, source, from)
	assert.Nil(t, got.ConfirmedAt, "a confirmation before the Project exists does not count")
	ceiling := 4.0
	require.NoError(t, repo.Confirm(ctx, chosen.ID, &ceiling))
	other := 9.0
	require.NoError(t, repo.Confirm(ctx, chosen.ID, &other))
	sum, err := repo.Allocated(ctx, source)
	require.NoError(t, err)
	assert.InDelta(t, 4.0, sum, 1e-9, "the second confirmation changes nothing")
}

func TestRepository_AVariantKeepsThePolicyAndVoicesAndAFinishedOneCountsWhatItSpent(t *testing.T) {
	db, ctx := testdb.Open(t), context.Background()
	projects, repo := repository.NewProjectRepository(db), variantrepo.New(db)
	policies, voices, gens := repository.NewPolicyRepository(db), repository.NewVoiceRepository(db), repository.NewGenerationRepository(db)
	source := domain.NewID()
	require.NoError(t, projects.Create(ctx, repository.NewProject{Project: domain.Project{
		ID: source, State: domain.StateDraft, Mode: domain.ModeAuto, ConfirmationLevel: domain.ConfirmKeyCheck,
		ProductionTemplate: domain.TemplateDrama, QualityPolicy: domain.QualityFast,
	}, Brief: domain.Brief{Subject: "猫"}}))
	require.NoError(t, db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO project_policy (project_id, max_retries, min_acceptance_score) VALUES (?, 1, 90)`, source)
		return err
	}))
	_, err := voices.Save(ctx, source, "美咲", "n", "v1")
	require.NoError(t, err)
	set, err := repo.CreateSet(ctx, source, []variantrepo.Pattern{{Angle: "a"}})
	require.NoError(t, err)

	child, err := repo.CreateChild(ctx, set.Variants[0].ID, "notice")
	require.NoError(t, err)

	want, err := policies.Get(ctx, source)
	require.NoError(t, err)
	got, err := policies.Get(ctx, child)
	require.NoError(t, err)
	assert.Equal(t, want.Limits, got.Limits)
	clones, err := voices.List(ctx, child)
	require.NoError(t, err)
	require.Len(t, clones, 1)
	assert.Equal(t, "v1", clones[0].VoiceID)

	ceiling := 4.0
	require.NoError(t, repo.Confirm(ctx, set.Variants[0].ID, &ceiling))
	require.NoError(t, gens.AddCost(ctx, domain.CostEntry{ProjectID: child, Provider: domain.ModelNanoBanana, EstimatedCost: 1.5}))
	require.NoError(t, db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE project SET state = 'EXPORTED' WHERE id = ?`, child)
		return err
	}))
	sum, err := repo.Allocated(ctx, source)
	require.NoError(t, err)
	assert.InDelta(t, 1.5, sum, 1e-9, "the rest of its ceiling is free again")
}
