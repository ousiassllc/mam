package editor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit/mcptest"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/editor"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/editortest"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/policy"
)

func TestStylePreset_RoughCutAppliesItAndKeepsWhatTheUserSetByHand(t *testing.T) {
	f := editortest.New(t, func(env *mcptest.Env, r *mcpkit.Registrar) {
		editor.Register(r, env.Services)
		policy.Register(r, env.Services)
	})
	project := map[string]any{"project_id": f.ProjectID}
	setPreset := func(name string) policy.SetStylePresetOutput {
		var out policy.SetStylePresetOutput
		f.CallOK("set_style_preset", map[string]any{"project_id": f.ProjectID, "style_preset": name}, &out)
		return out
	}
	timeline := func() editor.TimelineOutput {
		var out editor.TimelineOutput
		f.CallOK("get_edit_timeline", project, &out)
		return out
	}

	// A new Project is "auto": DRAMA without a Mood is minimal.
	var settings policy.SettingsOutput
	f.CallOK("get_project_settings", project, &settings)
	assert.Equal(t, "auto", settings.Setting)
	assert.Equal(t, "minimal", settings.Resolved)
	assert.Contains(t, f.CallError("set_style_preset", map[string]any{"project_id": f.ProjectID, "style_preset": "noir"}), "validation:")

	assert.Equal(t, "rich", setPreset("pop").SoundEffects)
	roughCut(t, f)
	cut := timeline()
	require.Len(t, cut.Clips, 1)
	assert.Equal(t, "pop", cut.Style.Preset)
	assert.Equal(t, editfx.MotionPushIn, cut.Clips[0].Motion.Type)

	// The clip is saved without the new fields: they stay, and only the motion becomes the user's.
	var saved editor.TimelineOutput
	f.CallOK("save_edit_timeline", oneClip(f, 0, 3, map[string]any{"motion": map[string]any{"type": "pan_right"}}).save(cut.ID), &saved)
	assert.Equal(t, cut.Style, saved.Style)
	assert.True(t, saved.Clips[0].Manual.Motion)
	assert.False(t, saved.Clips[0].Manual.Layout)
	assert.Equal(t, cut.Clips[0].Highlight, saved.Clips[0].Highlight)

	setPreset("luxury")
	assert.Equal(t, "pop", timeline().Style.Preset, "the preset applies from the next Rough Cut")
	roughCut(t, f)
	recut := timeline()
	assert.Equal(t, "luxury", recut.Style.Preset)
	assert.Equal(t, editfx.MotionPanRight, recut.Clips[0].Motion.Type)
}
