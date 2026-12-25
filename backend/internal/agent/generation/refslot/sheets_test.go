package refslot_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
)

const sheetsPlan = `{"references":[
	{"kind":"product","sheet":"shape","name":"Pouch","prompt":"Shape sheet of the pouch"},
	{"kind":"product","sheet":"detail","name":"Pouch","prompt":"Logo sheet of the pouch"},
	{"kind":"keyframe","prompt":"The pouch on a table"}]}`

func TestReferencePack_DetailSheetIsDrawnFromTheShapeSheet(t *testing.T) {
	_, image, refs, _ := build(t, supplied.ModeArrange, sheetsPlan)

	require.Len(t, refs, 3)
	assert.Empty(t, refs[0].Sheet)
	assert.Equal(t, domain.SheetDetail, refs[1].Sheet)
	detail := image.sent["Logo sheet of the pouch"]
	assert.Equal(t, []string{generated}, data(detail))
	assert.Len(t, detail.Options.Refs, 1)
}

func TestFresh_KeepsTheWorldStateImagesAndTheUsersStartFrame(t *testing.T) {
	face := artdirector.Plan{Kind: domain.RefCharacter, Name: "Mio"}
	set := refslot.Set{
		World:  domain.WorldContext{Characters: []domain.WorldCharacter{{Name: "Mio", FaceReferenceAssetID: "face"}}},
		Pinned: []domain.Reference{{Kind: domain.RefKeyframe, AssetID: "start", LibraryItem: "item"}},
	}
	start := []artdirector.Plan{{Kind: domain.RefKeyframe}}
	_, found := set.Resolve(context.Background(), anyAsset{}, "p", start)
	assert.Empty(t, found[0].Asset.ID, "a plain rebuild makes the start frame anew")

	set.Fresh()

	_, asset, ok := set.Reuse(context.Background(), anyAsset{}, "p", face)
	require.True(t, ok, "a rebuild does not redraw the face the user assigned")
	assert.Equal(t, "face", asset.ID)
	_, found = set.Resolve(context.Background(), anyAsset{}, "p", start)
	assert.Equal(t, "start", found[0].Asset.ID)
}

func TestResolve_ReusesTheGeometryAndLabelSlotsAndNeverRedrawsTheSuppliedPhoto(t *testing.T) {
	shape := artdirector.Plan{Kind: domain.RefProduct, Name: "Pouch", UseUploaded: true, SourceImage: 1}
	detail := artdirector.Plan{Kind: domain.RefProduct, Name: "Pouch", Sheet: domain.SheetDetail, UseUploaded: true}
	closeUp := detail
	closeUp.SourceImage = 2
	world := func(geometry, label string) domain.WorldContext {
		return domain.WorldContext{Products: []domain.WorldProduct{{Name: "Pouch", GeometryReferenceAssetID: geometry, LabelReferenceAssetID: label}}}
	}
	cases := map[string]struct {
		mode   supplied.Mode
		world  domain.WorldContext
		detail artdirector.Plan
		want   []string // the reused asset of each kept plan ("" is generated)
	}{
		"both slots":                     {supplied.ModeStrict, world("geo", "lab"), detail, []string{"geo", "lab"}},
		"label slot beside the photo":    {supplied.ModeStrict, world("", "lab"), detail, []string{"front", "lab"}},
		"strict without a close-up":      {supplied.ModeStrict, world("", ""), detail, []string{"front"}},
		"strict with a close-up photo":   {supplied.ModeStrict, world("", ""), closeUp, []string{"front", "logo"}},
		"arrange redraws held photos":    {supplied.ModeArrange, world("front", "logo"), closeUp, []string{"", ""}},
		"generated shape keeps a detail": {supplied.ModeStrict, world("geo", ""), detail, []string{"geo", ""}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			set := refslot.Set{Mode: c.mode, IDs: []string{"front", "logo"}, World: c.world,
				Photos: []refslot.Photo{{AssetID: "front"}, {AssetID: "logo"}}}

			_, found := set.Resolve(context.Background(), anyAsset{}, "p", []artdirector.Plan{shape, c.detail})

			var got []string
			for _, e := range found {
				got = append(got, e.Asset.ID)
			}
			assert.Equal(t, c.want, got)
		})
	}
}
