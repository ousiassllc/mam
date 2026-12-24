package packbuild_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/packbuild"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

func ids(photos []refslot.Photo) (out []string) {
	for _, p := range photos {
		out = append(out, p.AssetID)
	}
	return out
}

func TestProductPhotos_AreOnlyThePhotosTheProductReferencesAreMadeFrom(t *testing.T) {
	set := refslot.Set{Photos: []refslot.Photo{{AssetID: "person"}, {AssetID: "pouch"}, {AssetID: "logo"}, {AssetID: "box"}}}
	b := packbuild.New(repository.ShotRef{}, []artdirector.Plan{
		{Kind: domain.RefCharacter, Name: "Mio", UseUploaded: true, SourceImage: 1},
		{Kind: domain.RefProduct, Name: "Pouch", UseUploaded: true, SourceImage: 2},
		{Kind: domain.RefProduct, Name: "Pouch", Sheet: domain.SheetDetail, UseUploaded: true, SourceImage: 3},
		{Kind: domain.RefProduct, Name: "Box", UseUploaded: true, SourceImage: 4},
		{Kind: domain.RefProduct, Name: "Cup"},
		{Kind: domain.RefKeyframe},
	}, set, "16:9")

	assert.Equal(t, []string{"pouch", "logo"}, ids(b.ProductPhotos(1)))
	assert.Equal(t, []string{"logo", "pouch"}, ids(b.ProductPhotos(2)), "its own first")
	assert.Equal(t, []string{"box"}, ids(b.ProductPhotos(3)), "not another product's")
	assert.Nil(t, b.ProductPhotos(4), "a product no photo shows")
	assert.Equal(t, []string{"pouch", "logo", "box"}, ids(b.ProductPhotos(5)))
}

// A frame made alone plans no product: what the Product References of the Pack are, or were made from, counts.
func TestProductPhotos_OfAFrameMadeAloneComeFromThePack(t *testing.T) {
	set := refslot.Set{Photos: []refslot.Photo{{AssetID: "person"}, {AssetID: "pouch"}, {AssetID: "box"}}}
	b := packbuild.New(repository.ShotRef{}, []artdirector.Plan{{Kind: domain.RefEndFrame}}, set, "16:9")
	assert.Nil(t, b.ProductPhotos(0))

	b.Kept = []domain.Reference{
		{Kind: domain.RefCharacter, AssetID: "person"},
		{Kind: domain.RefProduct, AssetID: "drawn", Source: "pouch"},
		{Kind: domain.RefProduct, AssetID: "box"},
	}

	assert.Equal(t, []string{"pouch", "box"}, ids(b.ProductPhotos(0)))
}
