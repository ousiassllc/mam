package editplace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
)

func TestMarkManual_FlagsAClipWhoseInOrOutTheUserChanged(t *testing.T) {
	base := twoShots().Timeline
	edited := twoShots().Timeline
	edited.Clips[0].Out = 2.5

	editplace.MarkManual(&edited, base)

	assert.True(t, edited.Clips[0].Manual.Cut)
	assert.False(t, edited.Clips[1].Manual.Cut)

	again, _ := editplace.Finish(twoShots(), nil, editplace.Style{Previous: edited})
	assert.False(t, again.Clips[0].Manual.Cut, "the cut of a new Rough Cut is its own")
}

func TestFinish_AProductTakeThatMovesTheCameraGetsNoSecondMove(t *testing.T) {
	in := twoShots()
	a := in.Shots["a"]
	a.CameraMoves = true
	in.Shots["a"] = a

	for name, style := range map[string]editplace.Style{"no preset": {}, "clean": {Preset: cleanPreset()}} {
		tl, _ := editplace.Finish(in, nil, style)
		assert.Equal(t, editfx.Motion{}, tl.Clips[0].Motion, name)
		assert.NotEqual(t, editfx.Motion{}, tl.Clips[1].Motion, name)
	}

	in.Template = domain.TemplateDrama
	tl, _ := editplace.Finish(in, nil, editplace.Style{Preset: cleanPreset()})
	assert.NotEqual(t, editfx.Motion{}, tl.Clips[0].Motion, "other templates keep the preset's move")
}

func TestSpecCamera_MovesTellsAMoveFromAStillCamera(t *testing.T) {
	for movement, want := range map[string]bool{"slow_push_in": true, "gentle_orbit": true, "Dolly out": true, "static": false, "handheld": false, "": false} {
		assert.Equal(t, want, domain.SpecCamera{Movement: movement}.Moves(), movement)
	}
}

func TestInsertedEffects_AMovingProductInsertGetsNoSecondMove(t *testing.T) {
	clips := []domain.EditClip{{ShotID: "moving", Out: 2}, {ShotID: "still", Out: 2}}
	reqs := []domain.ReshootRequest{{ShotID: "moving"}, {ShotID: "still"}}

	editplace.InsertedEffects(clips, reqs, editfx.TimelineStyle{}, domain.TemplateProductCM, func(i int) bool { return i == 0 })

	assert.Equal(t, editfx.Motion{}, clips[0].Motion)
	assert.NotEqual(t, editfx.Motion{}, clips[1].Motion)
}

func cleanPreset() *stylepreset.Preset {
	p, _ := stylepreset.Named(stylepreset.Clean)
	return &p
}

func TestTimeline_KeepsTheSyncedCutPointAcrossASaveUntilAnotherClipComesBeforeIt(t *testing.T) {
	base := twoShots().Timeline
	base.Clips[1].Synced = true
	request := func(clips ...domain.EditClip) editplace.SaveRequest {
		var r editplace.SaveRequest
		for _, c := range clips {
			c.Synced = false // a client does not send it
			r.Clips = append(r.Clips, editplace.SaveClip{EditClip: c})
		}
		return r
	}

	same := request(base.Clips...).Timeline(base)
	editplace.MarkManual(&same, base)
	assert.True(t, same.Clips[1].Synced)

	swapped := request(base.Clips[1], base.Clips[0]).Timeline(base)
	editplace.MarkManual(&swapped, base)
	assert.False(t, swapped.Clips[0].Synced)
}
