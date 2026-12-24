package variantrepo_test

import (
	"context"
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
