package editor_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// The length the fades take must not be made up by undoing what the model just changed.
func TestReedit_TheModelsShorteningSurvivesTheFades(t *testing.T) {
	for name, tc := range map[string]struct {
		answer string
		last   float64
		total  float64
	}{
		"another clip makes up the length": {answer: `{"clips":[{"clip_index":3,"out_point":5}]}`, last: 5, total: 15},
		"a clip made a hard cut and the last one shortened": {
			answer: `{"clips":[{"clip_index":2,"transition":{"type":"cut"}},{"clip_index":3,"out_point":4.5}]}`, last: 4.5, total: 14.5,
		},
	} {
		cut := editor.RoughCut([]editor.ShotCut{
			{ShotID: "s1", TakeID: "t1", SceneIndex: 0, Planned: 5, TakeSeconds: 6},
			{ShotID: "s2", TakeID: "t2", SceneIndex: 1, Planned: 5, TakeSeconds: 6},
			{ShotID: "s3", TakeID: "t3", SceneIndex: 2, Planned: 5, TakeSeconds: 6},
		})
		in := editor.JudgeInput{Brief: domain.Brief{Duration: "15秒"}, Timeline: cut, Shots: map[string]editor.ShotFacts{}}

		tl, changed, err := editor.NewJudge(&fakeLLM{answer: tc.answer}).Reedit(context.Background(), in, nil)

		require.NoError(t, err, name)
		assert.True(t, changed, name)
		assert.Equal(t, tc.last, tl.Clips[2].Out, name)
		assert.InDelta(t, tc.total, tl.Duration(), 0.001, name)
	}
}

// A required text that only the caption showed stays on screen when the model rewrites the caption.
func TestReedit_KeepsTheRequiredTextsOfARewrittenCaption(t *testing.T) {
	in := judgeInput()
	in.Brief.RequiredTexts = []textel.Required{{Role: textel.RoleProductName, Text: "NEMUVA"}}
	in.Timeline.Clips[0].Caption = "NEMUVAで眠りを整える"

	tl, _, err := editor.NewJudge(&fakeLLM{answer: `{"clips":[{"clip_index":1,"caption":"ぐっすり"}]}`}).Reedit(context.Background(), in, nil)

	require.NoError(t, err)
	assert.True(t, textel.Shown(in.Brief.RequiredTexts[0], tl.Clips[0].Caption, tl.Clips[0].Texts) ||
		textel.Shown(in.Brief.RequiredTexts[0], tl.Clips[1].Caption, tl.Clips[1].Texts))
}

// The model's transitions give way when keeping them would leave the cut too short for the Brief.
func TestReedit_CutsTheModelsTransitionsThatWouldLeaveTheCutTooShort(t *testing.T) {
	cut := editor.RoughCut([]editor.ShotCut{
		{ShotID: "s1", TakeID: "t1", SceneIndex: 0, Planned: 5, TakeSeconds: 5},
		{ShotID: "s2", TakeID: "t2", SceneIndex: 1, Planned: 5, TakeSeconds: 5},
		{ShotID: "s3", TakeID: "t3", SceneIndex: 2, Planned: 5, TakeSeconds: 5},
	})
	in := editor.JudgeInput{Brief: domain.Brief{Duration: "15秒"}, Timeline: cut, Shots: map[string]editor.ShotFacts{}}
	model := &fakeLLM{answer: `{"clips":[{"clip_index":2,"transition":{"type":"dissolve","seconds":1.5}},{"clip_index":3,"transition":{"type":"dissolve","seconds":1.5}}]}`}

	tl, _, err := editor.NewJudge(model).Reedit(context.Background(), in, nil)

	require.NoError(t, err)
	assert.GreaterOrEqual(t, tl.Duration(), 15*(1-editor.DurationTolerance))
}
