package editor_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

// nemuva is the cut of the 03 NEMUVA run: three Shots of 3, 6 and 6 s, one per Scene, whose Takes
// are take seconds longer than planned.
func nemuva(spare float64) domain.EditTimeline {
	var shots []editor.ShotCut
	for i, planned := range []float64{3, 6, 6} {
		id := string(rune('a' + i))
		shots = append(shots, editor.ShotCut{ShotID: id, TakeID: "t-" + id, SceneIndex: i, Planned: planned, TakeSeconds: planned + spare})
	}
	return editor.RoughCut(shots)
}

func TestCoverTransitions_TheCutKeepsItsLengthWhenTheTakesHaveMoreToGive(t *testing.T) {
	before := nemuva(1)
	require.InDelta(t, 14.5, before.Duration(), 1e-9, "two 0.25 s fades take 0.5 s")

	got, notes := editor.CoverTransitions(before, nil, nil)

	assert.InDelta(t, 15, got.Duration(), 1e-9)
	assert.Equal(t, []float64{0, 3, 9}, got.Starts(), "every Scene starts where the plan put it")
	assert.InDelta(t, 3.25, got.Clips[0].Out, 1e-9, "the clip before runs on into its Take")
	assert.InDelta(t, 6.25, got.Clips[1].Out, 1e-9)
	assert.InDelta(t, 6, got.Clips[2].Out, 1e-9)
	assert.Equal(t, editfx.TransitionFade, got.Clips[1].Transition.Type)
	assert.Empty(t, notes)
	assert.InDelta(t, 3, before.Clips[0].Out, 1e-9, "the input is not modified")
}

func TestCoverTransitions_WithoutSpareMaterial(t *testing.T) {
	t.Run("a hard cut when the Takes are used whole", func(t *testing.T) {
		got, notes := editor.CoverTransitions(nemuva(0), nil, nil)

		assert.InDelta(t, 15, got.Duration(), 1e-9)
		assert.Equal(t, editfx.TransitionCut, got.Clips[1].Transition.Type)
		assert.Equal(t, editfx.TransitionCut, got.Clips[2].Transition.Type)
		assert.Len(t, notes, 2, "%v", notes)
	})
	t.Run("a shorter transition when they have a little", func(t *testing.T) {
		got, notes := editor.CoverTransitions(nemuva(0.1), nil, nil)

		assert.InDelta(t, 15, got.Duration(), 1e-9)
		assert.Equal(t, domain.Transition{Type: editfx.TransitionFade, Seconds: 0.2}, got.Clips[1].Transition, "both Takes give 0.1 s")
		assert.Equal(t, domain.Transition{Type: editfx.TransitionFade, Seconds: 0.1}, got.Clips[2].Transition, "only the last Take has 0.1 s left")
		assert.Len(t, notes, 2, "%v", notes)
	})
	t.Run("a hard cut below the shortest transition", func(t *testing.T) {
		got, _ := editor.CoverTransitions(nemuva(0.041), nil, nil)

		assert.InDelta(t, 15, got.Duration(), 1e-9)
		assert.Equal(t, editfx.TransitionCut, got.Clips[1].Transition.Type)
		assert.InDelta(t, 3, got.Clips[0].Out, 1e-9, "nothing is lengthened for a cut")
	})
	t.Run("the clip itself starts earlier for what the clip before lacks", func(t *testing.T) {
		tl := nemuva(0)
		tl.Clips[1].In, tl.Clips[1].Out, tl.Clips[1].SourceSeconds = 1, 7, 7

		got, _ := editor.CoverTransitions(tl, nil, nil)

		assert.InDelta(t, 0.75, got.Clips[1].In, 1e-9)
		assert.InDelta(t, 2.75, got.Starts()[1], 1e-9, "it comes in under the end of the clip before, its planned start still at 3 s")
	})
}

func TestCoverTransitions_LeavesTheClipsTheUserFixed(t *testing.T) {
	tl := nemuva(1)

	got, _ := editor.CoverTransitions(tl, map[string]editor.ShotFacts{"b": {EditingFixed: true}}, map[string]bool{"b": true})

	assert.Equal(t, tl.Clips[1].Out, got.Clips[1].Out, "its Out stays")
	assert.Equal(t, tl.Clips[1].Transition, got.Clips[1].Transition, "and the transition into it")
	assert.InDelta(t, 3.25, got.Clips[0].Out, 1e-9, "the clip before it covers its transition")
	assert.InDelta(t, 6, got.Clips[1].Out, 1e-9)
	// Joint b-c: b is fixed, so c gives: it runs on past its own Out.
	assert.InDelta(t, 6.25, got.Clips[2].Out, 1e-9)
	assert.Equal(t, editfx.TransitionFade, got.Clips[2].Transition.Type)
	assert.InDelta(t, 15, got.Duration(), 1e-9)
}

func TestCoverTransitions_ALongerClipBeforeAFixedTransitionKeepsTheLength(t *testing.T) {
	// The user's 2 s transition overlaps only half of the 1 s clip before it until that one runs on.
	tl := nemuva(5)
	tl.Clips[0].Out = 1
	tl.Clips[1].Transition.Seconds = 2
	tl.Clips[2].Transition = domain.Transition{Type: editfx.TransitionCut}

	got, _ := editor.CoverTransitions(tl, map[string]editor.ShotFacts{"b": {EditingFixed: true}}, map[string]bool{"b": true})

	assert.InDelta(t, 13, got.Duration(), 1e-9, "the 1 + 6 + 6 s of the clips")
	assert.Equal(t, tl.Clips[1], got.Clips[1])
}

func TestCoverTransitions_AFixedShotWithoutAUsersClipDoesNotShortenTheCut(t *testing.T) {
	// The first Rough Cut of a locked Shot: the fade into it is the Editor Agent's own.
	got, notes := editor.CoverTransitions(nemuva(0), map[string]editor.ShotFacts{"b": {EditingFixed: true}}, nil)

	assert.InDelta(t, 15, got.Duration(), 1e-9)
	assert.Equal(t, editfx.TransitionCut, got.Clips[1].Transition.Type)
	assert.NotEmpty(t, notes)

	_, notes = editor.CoverTransitions(nemuva(0), map[string]editor.ShotFacts{"b": {EditingFixed: true}}, map[string]bool{"b": true})
	assert.Contains(t, notes[0], "手動の編集のまま残したため、尺が 0.25 秒短くなります", "the user's own transition stays and is told of")
}

func TestCoverTransitions_TheClipsOwnSpareEndCoversWhenTheClipBeforeHasNone(t *testing.T) {
	tl := nemuva(0)
	tl.Clips[1].SourceSeconds, tl.Clips[2].SourceSeconds = 8, 8

	got, notes := editor.CoverTransitions(tl, nil, nil)

	assert.InDelta(t, 15, got.Duration(), 1e-9)
	assert.InDelta(t, 3, got.Clips[0].Out, 1e-9)
	assert.InDelta(t, 6.5, got.Clips[1].Out, 1e-9, "its own end covers the transition into it, then the one out of it")
	assert.InDelta(t, 6, got.Clips[2].Out, 1e-9)
	assert.Empty(t, notes)

	in := input(domain.TemplateSNSShort, "", got.Clips...)
	in.Timeline.Clips[1].Out = editor.FastClipSeconds + 0.25 // at the pace, plus what covers the transition
	_, findings, err := editor.NewJudge(nil).Judge(context.Background(), in)
	require.NoError(t, err)
	assert.NotContains(t, findingIssues(findings), "クリップ 2 が", "the covering material does not make a clip too long")
}

func TestAdvanceThenCover_TheJudgeFindsNoPaceOrLengthProblem(t *testing.T) {
	in := input(domain.TemplateSNSShort, "15秒", nemuva(1).Clips...)

	advanced, _ := editor.Advance(in)
	got, _ := editor.CoverTransitions(advanced, in.Shots, nil)
	in.Timeline = got
	_, findings, err := editor.NewJudge(nil).Judge(context.Background(), in)

	require.NoError(t, err)
	assert.GreaterOrEqual(t, got.Duration(), 15*(1-editor.DurationTolerance))
	issues := findingIssues(findings)
	assert.NotContains(t, issues, "Pace", "what runs on under a transition is not a longer clip: %s", issues)
	assert.NotContains(t, issues, "Hook", issues)
}

func TestCoverTransitions_TheRenderedNemuvaCutIs15Seconds(t *testing.T) {
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	tl, _ := editor.CoverTransitions(nemuva(1), nil, nil)
	source := filepath.Join(t.TempDir(), "take.mp4")
	require.NoError(t, os.WriteFile(source, testenv.PatternVideo(t, "90x160", 7), 0o600))
	cuts := make([]media.Cut, len(tl.Clips))
	for i, c := range tl.Clips {
		cuts[i] = media.Cut{Path: source, Start: c.In, End: c.Out, Transition: c.Transition.Type.XFade(), Overlap: c.Transition.Seconds}
	}

	info, err := tools.Render(context.Background(), cuts, media.RenderOptions{Draft: true}, filepath.Join(t.TempDir(), "v.mp4"))

	require.NoError(t, err)
	assert.InDelta(t, 15, info.Duration, 0.11, "one frame of the 10 fps source")
}

func TestDefaultMotion_AlternatesOnAProductCM(t *testing.T) {
	clips := nemuva(1).Clips
	clips[2].Motion = editfx.Motion{Type: editfx.MotionPanLeft, Amount: 0.2, Easing: editfx.EasingLinear}
	all := func(domain.EditClip) bool { return true }

	assert.Zero(t, editor.DefaultMotion(clips, domain.TemplateDrama, all))
	assert.Equal(t, 2, editor.DefaultMotion(clips, domain.TemplateProductCM, all))

	assert.Equal(t, editfx.MotionPushIn, clips[0].Motion.Type)
	assert.Equal(t, editfx.MotionPullOut, clips[1].Motion.Type)
	assert.Equal(t, editfx.MotionPanLeft, clips[2].Motion.Type, "a Motion that is set stays")
	assert.InDelta(t, 0.1, clips[0].Motion.Amount, 1e-9)

	fixed := nemuva(1).Clips
	editor.DefaultMotion(fixed, domain.TemplateProductCM, func(c domain.EditClip) bool { return c.ShotID != "a" })
	assert.Equal(t, editfx.Motion{}, fixed[0].Motion)
}
