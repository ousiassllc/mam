package suppliedrepo_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/suppliedrepo"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
)

func TestRegisterProduct_PutsTheTwoSheetsIntoTheGeometryAndLabelSlots(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	projects := repository.NewProjectRepository(db)
	projectID, front, logo := domain.NewID(), domain.NewID(), domain.NewID()
	asset := func(id string) domain.Asset {
		return domain.Asset{ID: id, ProjectID: projectID, Type: domain.AssetImage, FilePath: id + ".png", MimeType: "image/png"}
	}
	require.NoError(t, projects.Create(ctx, repository.NewProject{
		Project: domain.Project{ID: projectID, State: domain.StatePlanning, Mode: domain.ModeAuto, ConfirmationLevel: domain.ConfirmKeyCheck,
			ProductionTemplate: domain.TemplateProductCM, QualityPolicy: domain.QualityBalanced},
		Assets: []domain.Asset{asset(front), asset(logo)},
	}))
	store := suppliedrepo.New(db)

	require.NoError(t, store.RegisterProduct(ctx, projectID, "", domain.Reference{Kind: domain.RefProduct, Name: "Pouch", AssetID: front}))
	require.NoError(t, store.RegisterProduct(ctx, projectID, "", domain.Reference{Kind: domain.RefProduct, Name: "Pouch", Sheet: domain.SheetDetail, AssetID: logo}))

	world, err := repository.NewWorldRepository(db).World(ctx, projectID, "")
	require.NoError(t, err)
	p, ok := world.Product("Pouch")
	require.True(t, ok)
	assert.Equal(t, front, p.GeometryReferenceAssetID)
	assert.Equal(t, logo, p.LabelReferenceAssetID)
	items, err := repository.NewReferenceRepository(db).List(ctx, projectID, repository.ReferenceFilter{Kind: domain.RefProduct})
	require.NoError(t, err)
	var names []string
	for _, it := range items {
		names = append(names, it.Name)
	}
	assert.ElementsMatch(t, []string{"Pouch", "Pouch" + domain.DetailNameSuffix}, names)
}
