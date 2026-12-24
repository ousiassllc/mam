package frames_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/frames"
)

func TestFrames_AShotSavedBeforeEndFramesReadsAsItDid(t *testing.T) {
	shot := domain.Shot{ShotSpec: []byte(`{"references":[{"kind":"keyframe","asset_id":"k"},{"kind":"style","asset_id":"s"}]}`)}
	refs := shot.References()

	start, ok := frames.Find(refs, frames.Start)
	assert.True(t, ok)
	assert.Equal(t, "k", start.AssetID)
	_, ok = frames.Find(refs, frames.End)
	assert.False(t, ok)
}

func TestPut_ReplacesOnlyThatFrame(t *testing.T) {
	refs := []domain.Reference{{Kind: domain.RefKeyframe, AssetID: "k"}, {Kind: domain.RefEndFrame, AssetID: "old"}}

	got := frames.Put(refs, frames.End, domain.Reference{AssetID: "new"})

	assert.Equal(t, []domain.Reference{{Kind: domain.RefKeyframe, AssetID: "k"}, {Kind: domain.RefEndFrame, AssetID: "new"}}, got)
	assert.Equal(t, "old", refs[1].AssetID, "the input is not changed")
}
