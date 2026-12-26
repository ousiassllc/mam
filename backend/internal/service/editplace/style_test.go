package editplace_test

import (
	"encoding/json"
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

// cutInput is a PRODUCT / CM Rough Cut of three Shots in three Scenes; the first and the last show the product.
func cutInput(t *testing.T) editor.JudgeInput {
	t.Helper()
	tl, err := editor.RoughCut([]editor.ShotCut{
		{ShotID: "a", TakeID: "ta", Planned: 3, TakeSeconds: 5},
		{ShotID: "b", TakeID: "tb", SceneIndex: 1, Planned: 3, TakeSeconds: 5},
		{ShotID: "c", TakeID: "tc", SceneIndex: 2, Planned: 2, TakeSeconds: 5},
	}).Normalize()
	require.NoError(t, err)
	return editor.JudgeInput{Template: domain.TemplateProductCM, Timeline: tl, Shots: map[string]editor.ShotFacts{
		"a": {HasProduct: true}, "b": {Dialogue: "母: おいしいね"}, "c": {HasProduct: true, Telop: "新発売"},
	}}
}

func finish(t *testing.T, name stylepreset.Setting, previous domain.EditTimeline) domain.EditTimeline {
	t.Helper()
	var style editplace.Style
	if p, ok := stylepreset.Named(name); ok {
		style = editplace.Style{Preset: &p, Previous: previous}
	}
	tl, _ := editplace.Finish(cutInput(t), nil, style)
	tl, err := tl.Normalize()
	require.NoError(t, err)
	return tl
}

// save is what SaveTimeline does with a request made on base.
func save(t *testing.T, base domain.EditTimeline, body string) domain.EditTimeline {
	t.Helper()
	var req editplace.SaveRequest
	require.NoError(t, json.Unmarshal([]byte(body), &req))
	tl, err := req.Timeline(base).Normalize()
	require.NoError(t, err)
	editplace.MarkManual(&tl, base)
	return tl
}

func body(t *testing.T, tl domain.EditTimeline, edit func(clips []map[string]any, req map[string]any)) string {
	t.Helper()
	raw, err := json.Marshal(tl)
	require.NoError(t, err)
	var req map[string]any
	require.NoError(t, json.Unmarshal(raw, &req))
	var clips []map[string]any
	for _, c := range req["clips"].([]any) {
		m := c.(map[string]any)
		// What the web editor of before and an older MCP client do not send.
		for _, k := range []string{"crop", "end_card", "highlight", "manual"} {
			delete(m, k)
		}
		clips = append(clips, m)
	}
	delete(req, "style")
	edit(clips, req)
	out, err := json.Marshal(req)
	require.NoError(t, err)
	return string(out)
}

func TestFinish_WithoutAPresetIsByteForByteAsBefore(t *testing.T) {
	out, err := json.Marshal(finish(t, stylepreset.Unspecified, domain.EditTimeline{}))
	require.NoError(t, err)
	clip := func(shot, out, transition, motion string) string {
		return `{"shot_id":"` + shot + `","take_id":"t` + shot + `","kind":"main","source_seconds":5,"in_point":0,"out_point":` + out +
			`,"transition":{` + transition + `},"motion":{"type":"` + motion + `","amount":0.1,"easing":"smooth"}}`
	}
	var got domain.EditTimeline
	require.NoError(t, json.Unmarshal(out, &got))
	// The captions and texts come from the Editor Agent; the rest of the JSON is pinned.
	for i := range got.Clips {
		got.Clips[i].Caption, got.Clips[i].Texts = "", nil
	}
	stripped, err := json.Marshal(got)
	require.NoError(t, err)
	want := `{"clips":[` + clip("a", "3.25", `"type":"cut","seconds":0`, "push_in") + "," +
		clip("b", "3.25", `"type":"fade","seconds":0.25`, "pull_out") + "," + clip("c", "2", `"type":"fade","seconds":0.25`, "push_in") + `]}`
	assert.Equal(t, want, string(stripped))
	assert.NotContains(t, string(out), `"style"`)
}

func TestFinish_APresetSetsTheEffectsTogether(t *testing.T) {
	luxury := finish(t, stylepreset.Luxury, domain.EditTimeline{})
	preset, _ := stylepreset.Named(stylepreset.Luxury)
	assert.Equal(t, preset.Style(), luxury.Style)
	assert.Equal(t, editfx.TransitionFade, luxury.Clips[1].Transition.Type)
	assert.Equal(t, editfx.TransitionHBlur, luxury.Clips[2].Transition.Type)
	for _, c := range luxury.Clips {
		assert.Equal(t, preset.Motions[0], c.Motion)
		for _, e := range c.Texts {
			assert.Equal(t, textel.AnimationFade, e.Animation)
		}
	}
	assert.True(t, luxury.Clips[0].Highlight, "the first story clip showing the product")
	assert.False(t, luxury.Clips[2].Highlight)

	minimal := finish(t, stylepreset.Minimal, domain.EditTimeline{})
	for _, c := range minimal.Clips {
		assert.Equal(t, editfx.Motion{}, c.Motion)
		assert.Equal(t, editfx.TransitionCut, c.Transition.Type)
		assert.False(t, c.Highlight)
	}
}

func TestSave_OmittedEffectsStayAndAreNotManual(t *testing.T) {
	base := finish(t, stylepreset.Luxury, domain.EditTimeline{})
	base.Clips[1].Crop = editfx.Crop{X: 0.1, W: 0.8, H: 1}
	base.Clips[2].EndCard = true

	got := save(t, base, body(t, base, func([]map[string]any, map[string]any) {}))

	assert.Equal(t, base, got)
}

func TestRecut_KeepsWhatTheUserSetByHandThroughAPresetChange(t *testing.T) {
	base := finish(t, stylepreset.Luxury, domain.EditTimeline{})
	edited := save(t, base, body(t, base, func(clips []map[string]any, req map[string]any) {
		clips[0]["motion"] = map[string]any{"type": "pan_left"}
		clips[1]["transition"] = map[string]any{"type": "slide_up", "seconds": 0.5}
		clips[1]["caption"] = "手で書いた字幕"
		clips[2]["end_card"] = true
		req["style"] = map[string]any{"look": map[string]any{"color": 0.9, "tone": "cool"}, "overlay": map[string]any{"kind": "none"}}
	}))
	// A later save that omits the new fields keeps both the values and the flags.
	again := save(t, edited, body(t, edited, func([]map[string]any, map[string]any) {}))
	require.Equal(t, edited, again)

	for _, name := range []stylepreset.Setting{stylepreset.Luxury, stylepreset.Pop} {
		recut := finish(t, name, again)
		assert.Equal(t, editfx.MotionPanLeft, recut.Clips[0].Motion.Type, "%s", name)
		assert.Equal(t, domain.Transition{Type: editfx.TransitionSlideUp, Seconds: 0.5}, recut.Clips[1].Transition, "%s", name)
		assert.Equal(t, "手で書いた字幕", recut.Clips[1].Caption, "%s", name)
		assert.True(t, recut.Clips[2].EndCard, "%s", name)
		assert.Equal(t, editfx.Look{Color: 0.9, Tone: editfx.ToneCool}, recut.Style.Look, "%s", name)
		assert.Equal(t, editfx.Overlay{}, recut.Style.Overlay, "%s", name)
		assert.Equal(t, again.Clips[0].Manual, recut.Clips[0].Manual, "%s", name)
		assert.True(t, recut.Style.ManualLook && recut.Style.ManualOverlay, "%s", name)
	}
	// What the user did not touch follows the new preset.
	pop, _ := stylepreset.Named(stylepreset.Pop)
	assert.Equal(t, pop.MotionFor(1), finish(t, stylepreset.Pop, again).Clips[1].Motion)
}

// Only taking the end card off by hand keeps it off: a crop set by hand does not.
func TestFinish_ACropSetByHandStillGetsTheEndCard(t *testing.T) {
	base := finish(t, "", domain.EditTimeline{})
	cropped := save(t, base, body(t, base, func(clips []map[string]any, _ map[string]any) {
		clips[2]["crop"] = map[string]any{"x": 0, "y": 0.1, "w": 1, "h": 0.8}
	}))

	recut := finish(t, stylepreset.Clean, cropped)

	assert.True(t, recut.Clips[2].EndCard)
	assert.Equal(t, editfx.Crop{Y: 0.1, W: 1, H: 0.8}, recut.Clips[2].Crop)

	removed := save(t, recut, body(t, recut, func(clips []map[string]any, _ map[string]any) { clips[2]["end_card"] = false }))
	assert.False(t, finish(t, stylepreset.Clean, removed).Clips[2].EndCard, "taken off by hand")
}

func TestInsertedEffects_KeepWhatTheUserSetByHand(t *testing.T) {
	motion := editfx.Motion{Type: editfx.MotionPanLeft, Amount: 0.2, Easing: "linear"}
	texts := []textel.Element{{Role: textel.RoleBody, Text: "a"}}
	clips := []domain.EditClip{{ShotID: "new", Motion: motion, Texts: texts, Manual: editfx.ClipManual{Motion: true, Texts: true}}}

	editplace.InsertedEffects(clips, []domain.ReshootRequest{{ShotID: "new"}}, editfx.TimelineStyle{Preset: "pop"}, domain.TemplateDrama, func(int) bool { return false })

	assert.Equal(t, motion, clips[0].Motion)
	assert.Equal(t, texts, clips[0].Texts)
}

func TestInsertedEffects_AdditionalShotsFollowThePresetsMotion(t *testing.T) {
	clips := []domain.EditClip{{ShotID: "a"}, {ShotID: "new"}}
	editplace.InsertedEffects(clips, []domain.ReshootRequest{{ShotID: "new"}}, editfx.TimelineStyle{Preset: "pop"}, domain.TemplateDrama, func(int) bool { return false })
	pop, _ := stylepreset.Named(stylepreset.Pop)
	assert.Equal(t, editfx.Motion{}, clips[0].Motion)
	assert.Equal(t, pop.MotionFor(1), clips[1].Motion)
}
