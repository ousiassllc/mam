package refslot_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
)

type anyAsset struct{}

func (anyAsset) Get(_ context.Context, _, id string) (domain.Asset, error) {
	return domain.Asset{ID: id}, nil
}

// The image a Product Reference reuses: the pinned one, then the World State's, then (strict only) the supplied photo.
func TestSet_Reuse_OrderOfTheProductReference(t *testing.T) {
	pinned := []domain.Reference{{Kind: domain.RefProduct, Name: "Pouch", AssetID: "pinned", LibraryItem: "item"}}
	held := func(id string) domain.WorldContext {
		return domain.WorldContext{Products: []domain.WorldProduct{{Name: "Pouch", GeometryReferenceAssetID: id}}}
	}
	for name, c := range map[string]struct {
		mode   supplied.Mode
		pinned []domain.Reference
		world  domain.WorldContext
		use    bool
		want   string // "": generated
	}{
		"strict, pinned":                        {supplied.ModeStrict, pinned, held("world"), true, "pinned"},
		"strict, world":                         {supplied.ModeStrict, nil, held("world"), true, "world"},
		"strict, photo":                         {supplied.ModeStrict, nil, domain.WorldContext{}, true, "second"},
		"strict, the photo is not the material": {supplied.ModeStrict, nil, domain.WorldContext{}, false, ""},
		"arrange, pinned":                       {supplied.ModeArrange, pinned, held("world"), true, "pinned"},
		"arrange, world":                        {supplied.ModeArrange, nil, held("world"), true, "world"},
		"arrange, world holds a supplied photo": {supplied.ModeArrange, nil, held("second"), true, ""},
		"arrange, photo":                        {supplied.ModeArrange, nil, domain.WorldContext{}, true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			set := refslot.Set{Mode: c.mode, IDs: []string{"first", "second"}, Pinned: c.pinned, World: c.world,
				Photos: []refslot.Photo{{AssetID: "first"}, {AssetID: "second"}}}

			_, asset, ok := set.Reuse(context.Background(), anyAsset{}, "p", artdirector.Plan{Kind: domain.RefProduct, Name: "Pouch", UseUploaded: c.use, SourceImage: 2})

			assert.Equal(t, c.want != "", ok)
			assert.Equal(t, c.want, asset.ID)
		})
	}
}
