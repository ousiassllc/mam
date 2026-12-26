package editplace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
)

var required = []textel.Required{{Role: textel.RolePR, Text: "PR"}, {Role: textel.RolePrice, Text: "1,280円"}}

func twoShots() editor.JudgeInput {
	shots := []editor.ShotCut{{ShotID: "a", TakeID: "ta", Planned: 3, TakeSeconds: 5}, {ShotID: "b", TakeID: "tb", SceneIndex: 1, Planned: 3, TakeSeconds: 5}}
	return editor.JudgeInput{
		Brief: domain.Brief{Duration: "6秒", RequiredTexts: required}, Template: domain.TemplateProductCM, Timeline: editor.RoughCut(shots),
		Shots: map[string]editor.ShotFacts{"a": {SelectedTakeID: "ta", TakeReady: true}, "b": {SelectedTakeID: "tb", TakeReady: true}},
	}
}

func roles(c domain.EditClip) []textel.Role {
	out := []textel.Role{}
	for _, e := range c.Texts {
		out = append(out, e.Role)
	}
	return out
}

func TestFinish_WithoutAPresetAnUneditedPreviousVersionChangesNothing(t *testing.T) {
	first, _ := editplace.Finish(twoShots(), nil, editplace.Style{})

	again, _ := editplace.Finish(twoShots(), nil, editplace.Style{Previous: first})

	assert.Equal(t, first, again)
}

func TestFinish_WithoutAPresetWhatTheUserSetByHandStays(t *testing.T) {
	prev, _ := editplace.Finish(twoShots(), nil, editplace.Style{})
	prev.Style.Look, prev.Style.ManualLook = editfx.Look{Color: 0.5}, true
	prev.Style.Overlay, prev.Style.ManualOverlay = editfx.Overlay{Kind: editfx.OverlayBokeh, Intensity: 0.4}, true
	prev.Clips[0].Motion, prev.Clips[0].Manual.Motion = editfx.Motion{}, true
	prev.Clips[1].EndCard, prev.Clips[1].Manual = true, editfx.ClipManual{Layout: true, EndCard: true}

	tl, _ := editplace.Finish(twoShots(), nil, editplace.Style{Previous: prev})

	assert.Equal(t, prev.Style, tl.Style)
	assert.Equal(t, editfx.Motion{}, tl.Clips[0].Motion)
	assert.True(t, tl.Clips[1].EndCard)
}

func TestFinish_TheRequiredTextsHandSetTextsLeaveOutAreLaidAgain(t *testing.T) {
	clean, _ := stylepreset.Named(stylepreset.Clean)
	for name, preset := range map[string]*stylepreset.Preset{"no preset": nil, "clean": &clean} {
		t.Run(name, func(t *testing.T) {
			prev, _ := editplace.Finish(twoShots(), nil, editplace.Style{Preset: preset})
			// The user rewrote the texts of the closing clip; the price and the PR mark are gone from it.
			prev.Clips[1].Texts = []textel.Element{{Role: textel.RoleBody, Text: "手書き", Position: textel.PositionTop, Align: textel.AlignCenter}}
			prev.Clips[1].Manual.Texts = true

			tl, _ := editplace.Finish(twoShots(), nil, editplace.Style{Preset: preset, Previous: prev})

			require.Len(t, tl.Clips, 2)
			assert.Equal(t, []textel.Role{textel.RoleBody, textel.RolePR, textel.RolePrice}, roles(tl.Clips[1]))
			assert.Equal(t, "手書き", tl.Clips[1].Texts[0].Text)
			assert.Equal(t, preset != nil, tl.Clips[1].EndCard, "editing the texts of the end card keeps it an end card")
		})
	}
}

func TestFinish_TextsLaidAgainOnAnEndCardTakeItsPlacesAndThePresetsEntrance(t *testing.T) {
	minimal, _ := stylepreset.Named(stylepreset.Minimal)
	prev, _ := editplace.Finish(twoShots(), nil, editplace.Style{Preset: &minimal})
	// The user took every text off the closing card.
	prev.Clips[1].Texts, prev.Clips[1].Manual.Texts = nil, true

	tl, _ := editplace.Finish(twoShots(), nil, editplace.Style{Preset: &minimal, Previous: prev})

	for _, e := range tl.Clips[1].Texts {
		assert.Empty(t, e.Animation, "minimal does not animate %s", e.Role)
		if e.Role == textel.RolePrice {
			assert.Equal(t, textel.PositionBottom, e.Position)
			assert.Positive(t, e.Start)
		}
	}
}

// A Reshoot insert can end the story. A new Rough Cut with an end card still closes on the last story Shot, as when the
// insert was added.
func TestFinish_AnAdditionalShotAtTheEndDoesNotBecomeTheEndCard(t *testing.T) {
	clean, _ := stylepreset.Named(stylepreset.Clean)
	in := twoShots()
	in.Timeline = editor.RoughCut([]editor.ShotCut{
		{ShotID: "a", TakeID: "ta", Planned: 3, TakeSeconds: 5},
		{ShotID: "b", TakeID: "tb", SceneIndex: 1, Planned: 3, TakeSeconds: 5},
		{ShotID: "c", TakeID: "tc", SceneIndex: 1, Planned: 1.5, TakeSeconds: 5, Kind: domain.ClipInsert},
	})
	in.Shots["c"] = editor.ShotFacts{SelectedTakeID: "tc", TakeReady: true}

	tl, _ := editplace.Finish(in, nil, editplace.Style{Preset: &clean})

	require.Len(t, tl.Clips, 3)
	assert.Equal(t, []string{"a", "c", "b"}, []string{tl.Clips[0].ShotID, tl.Clips[1].ShotID, tl.Clips[2].ShotID})
	assert.Equal(t, []bool{false, false, true}, []bool{tl.Clips[0].EndCard, tl.Clips[1].EndCard, tl.Clips[2].EndCard})
	assert.Contains(t, roles(tl.Clips[2]), textel.RolePrice)
}

// Changing the layout of the end card (a crop here) does not take the places and the order of its texts away.
func TestFinish_AnEndCardWithAHandSetLayoutIsStillArranged(t *testing.T) {
	clean, _ := stylepreset.Named(stylepreset.Clean)
	prev, _ := editplace.Finish(twoShots(), nil, editplace.Style{Preset: &clean})
	prev.Clips[1].Crop, prev.Clips[1].Manual.Layout = editfx.Crop{X: 0.1, Y: 0.1, W: 0.8, H: 0.8}, true

	tl, _ := editplace.Finish(twoShots(), nil, editplace.Style{Preset: &clean, Previous: prev})

	assert.Equal(t, prev.Clips[1].Crop, tl.Clips[1].Crop)
	assert.Equal(t, prev.Clips[1].Texts, tl.Clips[1].Texts)
}

func TestFinish_AClipTheUserMadeTheEndCardIsTheOnlyOne(t *testing.T) {
	clean, _ := stylepreset.Named(stylepreset.Clean)
	prev, _ := editplace.Finish(twoShots(), nil, editplace.Style{Preset: &clean})
	prev.Clips[0].EndCard, prev.Clips[0].Manual = true, editfx.ClipManual{Layout: true, EndCard: true}
	prev.Clips[1].EndCard = false

	tl, _ := editplace.Finish(twoShots(), nil, editplace.Style{Preset: &clean, Previous: prev})

	assert.Equal(t, []bool{true, false}, []bool{tl.Clips[0].EndCard, tl.Clips[1].EndCard})
}
