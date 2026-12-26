package editor_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// even is the Rough Cut of three Shots of 5 s, one per Scene, with Takes of take seconds.
func even(take float64) domain.EditTimeline {
	var shots []editor.ShotCut
	for i := range 3 {
		shots = append(shots, editor.ShotCut{ShotID: fmt.Sprintf("s%d", i+1), TakeID: fmt.Sprintf("t%d", i+1), SceneIndex: i, Planned: 5, TakeSeconds: take})
	}
	return editor.RoughCut(shots)
}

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
		cut := even(6)
		cut.Clips[2].Out = 5.5 // the last clip already runs on for what the two fades take
		in := editor.JudgeInput{Brief: domain.Brief{Duration: "15秒"}, Timeline: cut, Shots: map[string]editor.ShotFacts{}}

		tl, _, changed, err := editor.NewJudge(&fakeLLM{answer: tc.answer}).Reedit(context.Background(), in, nil)

		require.NoError(t, err, name)
		assert.True(t, changed, name)
		assert.Equal(t, tc.last, tl.Clips[2].Out, name)
		assert.InDelta(t, tc.total, tl.Duration(), 0.001, name)
	}
}

// A cut whose transitions are already covered is not lengthened again by a re-edit that changes nothing.
func TestReedit_LeavesACoveredCutAsItIs(t *testing.T) {
	for name, cut := range map[string]domain.EditTimeline{"3/6/6 s": nemuva(1), "5/5/5 s": even(6)} {
		covered, _ := editor.CoverTransitions(cut, nil, nil)
		for _, template := range []domain.ProductionTemplate{"", domain.TemplateSNSShort, domain.TemplateProductCM, domain.TemplateDrama} {
			in := input(template, "15秒", covered.Clips...)

			tl, _, changed, err := editor.NewJudge(&fakeLLM{answer: `{"clips":[]}`}).Reedit(context.Background(), in, nil)

			require.NoError(t, err, "%s %s", name, template)
			assert.False(t, changed, "%s %s: %+v", name, template, tl.Clips)
			assert.InDelta(t, 15, tl.Duration(), 0.001, "%s %s", name, template)
		}
	}
}

// Without a Brief Duration too, what runs on under a transition is not a clip over its Hook time.
func TestReedit_WithoutABriefDurationKeepsTheCoveringMaterial(t *testing.T) {
	covered, _ := editor.CoverTransitions(nemuva(1), nil, nil)

	tl, _, _, err := editor.NewJudge(nil).Reedit(context.Background(), input(domain.TemplateSNSShort, "", covered.Clips...), nil)

	require.NoError(t, err)
	assert.Equal(t, 3.25, tl.Clips[0].Out)
}

// What the model's shorter range leaves uncovered is made up at the joints, not past the Brief Duration.
func TestReedit_MakesUpOnlyWhatTheCutIsShortOf(t *testing.T) {
	covered, _ := editor.CoverTransitions(nemuva(1), nil, nil)
	in := input("", "15秒", covered.Clips...)

	tl, _, _, err := editor.NewJudge(&fakeLLM{answer: `{"clips":[{"clip_index":2,"out_point":5.9}]}`}).Reedit(context.Background(), in, nil)

	require.NoError(t, err)
	assert.Equal(t, 5.9, tl.Clips[1].Out, "the model's range stays")
	assert.InDelta(t, 15, tl.Duration(), 0.001)
}

// An end card the model shortens still shows the price before the call to action.
func TestReedit_KeepsTheOrderOfAShortenedEndCard(t *testing.T) {
	in := input(domain.TemplateProductCM, "", domain.EditClip{ShotID: "a", TakeID: "ta", SourceSeconds: 5, Out: 3, EndCard: true,
		Texts: []textel.Element{
			{Role: textel.RolePrice, Text: "1,280円", Position: textel.PositionBottom, Start: 0.3},
			{Role: textel.RoleCTA, Text: "こちら", Position: textel.PositionBottom, Start: 0.9},
		}})

	tl, _, _, err := editor.NewJudge(&fakeLLM{answer: `{"clips":[{"clip_index":1,"out_point":0.6}]}`}).Reedit(context.Background(), in, nil)

	require.NoError(t, err)
	require.InDelta(t, 0.6, tl.Clips[0].Length(), 0.001)
	require.Len(t, tl.Clips[0].Texts, 2)
	price, cta := tl.Clips[0].Texts[0], tl.Clips[0].Texts[1]
	assert.Equal(t, textel.RolePrice, price.Role)
	assert.Less(t, price.Start, cta.Start)
	assert.Less(t, cta.Start, tl.Clips[0].Length())
}

// A required text that only the caption showed stays on screen when the model rewrites the caption.
func TestReedit_KeepsTheRequiredTextsOfARewrittenCaption(t *testing.T) {
	in := judgeInput()
	in.Brief.RequiredTexts = []textel.Required{{Role: textel.RoleProductName, Text: "NEMUVA"}}
	in.Timeline.Clips[0].Caption = "NEMUVAで眠りを整える"

	tl, _, _, err := editor.NewJudge(&fakeLLM{answer: `{"clips":[{"clip_index":1,"caption":"ぐっすり"}]}`}).Reedit(context.Background(), in, nil)

	require.NoError(t, err)
	assert.True(t, textel.Shown(in.Brief.RequiredTexts[0], tl.Clips[0].Caption, tl.Clips[0].Texts) ||
		textel.Shown(in.Brief.RequiredTexts[0], tl.Clips[1].Caption, tl.Clips[1].Texts))
}

// The model's transitions give way when keeping them would leave the cut too short for the Brief.
func TestReedit_CutsTheModelsTransitionsThatWouldLeaveTheCutTooShort(t *testing.T) {
	cut := even(5)
	in := editor.JudgeInput{Brief: domain.Brief{Duration: "15秒"}, Timeline: cut, Shots: map[string]editor.ShotFacts{}}
	model := &fakeLLM{answer: `{"clips":[{"clip_index":2,"transition":{"type":"dissolve","seconds":1.5}},{"clip_index":3,"transition":{"type":"dissolve","seconds":1.5}}]}`}

	tl, notes, _, err := editor.NewJudge(model).Reedit(context.Background(), in, nil)

	require.NoError(t, err)
	assert.GreaterOrEqual(t, tl.Duration(), 15*(1-editor.DurationTolerance))
	assert.Len(t, notes, 2, "the transitions that gave way are told: %v", notes)
}
