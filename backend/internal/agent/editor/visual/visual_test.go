package visual_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/agent/editor/visual"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

var letterbox = editfx.Crop{Y: 0.342, W: 1, H: 0.316}

// slideshow is a cut of two still clips, the first letterboxed, with telops that just appear: what the Editor Judge passed before.
func slideshow() editor.JudgeInput {
	clip := func(shot string) domain.EditClip {
		return domain.EditClip{ShotID: shot, TakeID: "t" + shot, In: 0, Out: 5, Transition: domain.Transition{Type: editfx.TransitionCut}}
	}
	a, b := clip("1"), clip("2")
	a.Caption = "ぐっすり眠る"
	b.Texts = []textel.Element{{Role: textel.RolePR, Text: "PR"}, {Role: textel.RoleBody, Text: "朝まで"}}
	return editor.JudgeInput{
		Brief:    domain.Brief{Duration: "10秒"},
		Timeline: domain.EditTimeline{Clips: []domain.EditClip{a, b}},
		Shots: map[string]editor.ShotFacts{
			"1": {Label: "Shot 1", SelectedTakeID: "t1", TakeReady: true},
			"2": {Label: "Shot 2", SelectedTakeID: "t2", TakeReady: true},
		},
		Direction: visual.Direction{Preset: "clean", Measures: map[string]editfx.Measure{"1": {Motion: 0.66, Bars: letterbox}, "2": {Motion: 0.3}}},
	}
}

func clipsOf(in editor.JudgeInput) visual.Clips {
	return visual.Of(in.Timeline, in.Direction, in.Shots, in.Brief.RequiredTexts)
}

// found are the clip numbers of the findings by the kind of the finding.
func found(in editor.JudgeInput) map[string][]int {
	out := map[string][]int{}
	for _, f := range visual.Findings(clipsOf(in)) {
		kind := "telop"
		switch {
		case f.ClipIndex == 0:
		case f.Action[len(f.Action)-len("足す"):] == "足す":
			kind = "still"
		default:
			kind = "bars"
		}
		out[kind] = append(out[kind], f.ClipIndex)
	}
	return out
}

func TestFindings(t *testing.T) {
	all := map[string][]int{"still": {1, 2}, "bars": {1}, "telop": {0}}
	tests := []struct {
		name   string
		mutate func(*editor.JudgeInput)
		want   map[string][]int
	}{
		{"a still letterboxed cut with plain telops", func(*editor.JudgeInput) {}, all},
		{"nothing measured: only the telops are told", func(in *editor.JudgeInput) { in.Direction.Measures = nil }, map[string][]int{"telop": {0}}},
		{"a moving picture", func(in *editor.JudgeInput) {
			in.Direction.Measures["2"] = editfx.Measure{Motion: 4}
		}, map[string][]int{"still": {1}, "bars": {1}, "telop": {0}}},
		{"a Motion moves the still clip", func(in *editor.JudgeInput) {
			in.Timeline.Clips[1].Motion = editfx.Motion{Type: editfx.MotionPanLeft, Amount: 0.1}
		}, map[string][]int{"still": {1}, "bars": {1}, "telop": {0}}},
		{"a short still clip", func(in *editor.JudgeInput) { in.Timeline.Clips[1].Out = 1 }, map[string][]int{"still": {1}, "bars": {1}, "telop": {0}}},
		{"the Crop takes the bars away", func(in *editor.JudgeInput) { in.Timeline.Clips[0].Crop = letterbox }, map[string][]int{"still": {1, 2}, "telop": {0}}},
		{"a Crop that keeps the bars", func(in *editor.JudgeInput) { in.Timeline.Clips[0].Crop = editfx.Crop{X: 0.1, W: 0.8, H: 1} }, all},
		{"an animated element", func(in *editor.JudgeInput) { in.Timeline.Clips[1].Texts[1].Animation = textel.AnimationPop }, map[string][]int{"still": {1, 2}, "bars": {1}}},
		{"animated captions", func(in *editor.JudgeInput) { in.Timeline.Style.CaptionAnimation = "pop" }, map[string][]int{"still": {1, 2}, "bars": {1}}},
		{"the PR mark is no telop", func(in *editor.JudgeInput) {
			in.Timeline.Clips[0].Caption = ""
			in.Timeline.Clips[1].Texts = in.Timeline.Clips[1].Texts[:1]
		}, map[string][]int{"still": {1, 2}, "bars": {1}}},
		{"the minimal preset keeps only the bars", func(in *editor.JudgeInput) { in.Direction.Preset = "minimal" }, map[string][]int{"bars": {1}}},
		{"a Project without a Style Preset is not judged", func(in *editor.JudgeInput) { in.Direction.Preset = "" }, map[string][]int{}},
		{"the user chose captions that just appear", func(in *editor.JudgeInput) {
			in.Timeline.Style.ManualCaptionAnimation = true
			in.Timeline.Clips[1].Texts = nil
			in.Timeline.Clips[1].Caption = "朝まで"
		}, map[string][]int{"still": {1, 2}, "bars": {1}}},
		{"a fixed Shot", func(in *editor.JudgeInput) {
			f := in.Shots["1"]
			f.EditingFixed = true
			in.Shots["1"] = f
		}, map[string][]int{"still": {2}, "telop": {0}}},
		{"what the user set by hand", func(in *editor.JudgeInput) {
			in.Timeline.Clips[0].Manual = editfx.ClipManual{Motion: true, Layout: true}
			in.Timeline.Clips[1].Manual = editfx.ClipManual{Texts: true}
		}, map[string][]int{"still": {2}, "telop": {0}}},
		// The animation of the captions is the whole timeline's: it would change the user's caption.
		{"a caption of the user and no other telop to animate", func(in *editor.JudgeInput) {
			in.Timeline.Clips[0].Manual.Texts = true
			in.Timeline.Clips[1].Texts = nil
			in.Timeline.Clips[1].Caption = "朝まで"
		}, map[string][]int{"still": {1, 2}, "bars": {1}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := slideshow()
			tc.mutate(&in)

			assert.Equal(t, tc.want, found(in))
		})
	}
}

// One Re-edit settles what the Judge found: the next judgement passes and the Editor Agent has nothing left to change.
func TestJudge_OneReeditSettlesTheDirectionOfThePicture(t *testing.T) {
	in := slideshow()
	before, err := in.Timeline.Normalize()
	require.NoError(t, err)
	in.Timeline = before
	judge := editor.NewJudge(nil)
	verdict, findings, err := judge.Judge(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, domain.EditorReEdit, verdict)

	tl, notes, changed, err := judge.Reedit(context.Background(), in, findings)

	require.NoError(t, err)
	assert.True(t, changed)
	assert.NotEmpty(t, notes)
	assert.Equal(t, editfx.MotionPushIn, tl.Clips[0].Motion.Type)
	assert.Equal(t, editfx.MotionPullOut, tl.Clips[1].Motion.Type)
	assert.Equal(t, letterbox, tl.Clips[0].Crop)
	assert.Equal(t, "fade", tl.Style.CaptionAnimation)
	assert.Empty(t, tl.Clips[1].Texts[0].Animation, "the PR mark is there from the first frame")
	assert.Equal(t, textel.AnimationFade, tl.Clips[1].Texts[1].Animation)
	assert.Empty(t, in.Timeline.Clips[1].Texts[1].Animation, "the judged timeline is not touched")

	in.Timeline = tl
	verdict, findings, err = judge.Judge(context.Background(), in)
	require.NoError(t, err)
	assert.Equal(t, domain.EditorPass, verdict, "%+v", findings)
	_, _, changed, err = judge.Reedit(context.Background(), in, findings)
	require.NoError(t, err)
	assert.False(t, changed)
}

type recorder struct{ system, user string }

func (r *recorder) Complete(_ context.Context, _ llm.Agent, req llm.Request) (llm.Response, error) {
	r.system, r.user = req.System, req.User
	return llm.Response{Text: `{"verdict":"pass","findings":[]}`}, nil
}

func TestJudge_TellsTheModelTheMeasuredValues(t *testing.T) {
	model := &recorder{}

	_, _, err := editor.NewJudge(model).Judge(context.Background(), slideshow())

	require.NoError(t, err)
	assert.Contains(t, model.system, "黒帯")
	assert.Contains(t, model.user, "画面の動き(YDIF): 0.66 / 黒帯: あり / テロップの登場アニメーション: なし")
	assert.Contains(t, model.user, "画面の動き(YDIF): 0.30")
}

func TestJudge_AProjectWithoutAStylePresetIsJudgedAndToldAsBefore(t *testing.T) {
	in := slideshow()
	in.Direction.Preset = ""
	model := &recorder{}

	verdict, findings, err := editor.NewJudge(model).Judge(context.Background(), in)

	require.NoError(t, err)
	assert.Equal(t, domain.EditorPass, verdict, "%+v", findings)
	assert.NotContains(t, model.system, "黒帯")
	assert.NotContains(t, model.user, "YDIF")
}
