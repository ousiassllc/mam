package plannertest

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// These are the tests of audiodirector.Planner. They live here, apart from the Director's, so that the line limit of
// package audiodirector (.linterly-baseline) does not grow.

// fakePlanner answers the Planner's model call with a fixed text.
type fakePlanner struct {
	answer string
	err    error
}

func (f *fakePlanner) Complete(context.Context, llm.Agent, llm.Request) (llm.Response, error) {
	return llm.Response{Text: f.answer}, f.err
}

// twoScenes is a cut of 10 seconds: a fast first Scene (4 clips in 4 s) and a slow second one (1 clip in 6 s).
func twoScenes() []audiodirector.Scene {
	return []audiodirector.Scene{
		{Index: 1, Title: "出会い", Location: "駅前の広場", Start: 0, End: 4, Clips: 4, Lines: []string{"美咲: こんにちは"}},
		{Index: 2, Title: "別れ", Start: 4, End: 10, Clips: 1, Lines: []string{"ナレーション: 夕暮れ"}},
	}
}

func TestPlanner_WithoutAModelThePlanFollowsTheTempoMoodAndLocation(t *testing.T) {
	scope := domain.AudioScopeOf(domain.QualityBalanced)

	plan, err := audiodirector.NewPlanner(nil).Plan(context.Background(), audiodirector.PlanInput{
		Brief: domain.Brief{Mood: "温かい"}, Scenes: twoScenes(), Scope: scope,
	})

	require.NoError(t, err)
	assert.Contains(t, plan[1].BGM, "温かい")
	assert.Contains(t, plan[1].BGM, "upbeat")
	assert.Contains(t, plan[2].BGM, "slow")
	assert.Contains(t, plan[1].Ambience, "駅前の広場")
	assert.Empty(t, plan[2].Ambience, "no location, no ambience")
	assert.Empty(t, plan[1].Effects, "effects need a model that understands the story")
}

func TestPlanner_ModelAnswerIsClampedToTheSceneAndScope(t *testing.T) {
	scope := domain.AudioScopeOf(domain.QualityBalanced) // no Foley
	fake := &fakePlanner{answer: "```json\n" + `{"scenes":[{"index":1,"emotion":"喜び","bgm":"  bright ukulele  ","ambience":"birds","effects":[
		{"layer":"foley","at_seconds":1,"duration_seconds":1,"prompt":"footsteps"},
		{"layer":"se","at_seconds":1,"duration_seconds":30,"prompt":"long rumble"},
		{"layer":"se","at_seconds":9.9,"duration_seconds":2,"prompt":"too little of the Scene is left"},
		{"layer":"se","at_seconds":9,"duration_seconds":2,"prompt":"runs off the Scene end"},
		{"layer":"se","at_seconds":-1,"duration_seconds":1,"prompt":"before the Scene"},
		{"layer":"se","at_seconds":1,"duration_seconds":1,"prompt":"  "},
		{"layer":"music","at_seconds":1,"duration_seconds":1,"prompt":"not a one-shot layer"}]},
		{"index":7,"bgm":"a Scene that does not exist"}]}` + "\n```"}

	plan, err := audiodirector.NewPlanner(fake).Plan(context.Background(), audiodirector.PlanInput{Scenes: []audiodirector.Scene{{Index: 1, Start: 0, End: 10, Clips: 4}}, Scope: scope})

	require.NoError(t, err)
	sp := plan[1]
	assert.Equal(t, "喜び", sp.Emotion)
	assert.Equal(t, "bright ukulele", sp.BGM)
	assert.Equal(t, "birds", sp.Ambience)
	require.Len(t, sp.Effects, 2, "Foley is outside BALANCED; out-of-scene, blank, too-short and unknown-layer effects are dropped")
	assert.Equal(t, "long rumble", sp.Effects[0].Prompt)
	assert.InDelta(t, audiodirector.MaxEffectSeconds, sp.Effects[0].Seconds, 1e-9)
	assert.InDelta(t, 1.0, sp.Effects[1].Seconds, 1e-9, "an effect is cut at the end of its Scene")
	assert.NotContains(t, plan, 7)
}

func TestPlanner_ModelFailureIsReturned(t *testing.T) {
	boom := errors.New("provider down")

	_, err := audiodirector.NewPlanner(&fakePlanner{err: boom}).Plan(context.Background(), audiodirector.PlanInput{Scenes: twoScenes(), Scope: domain.AudioScopeOf(domain.QualityFast)})

	assert.ErrorIs(t, err, boom)
}

func TestPlanner_EffectShorterThanTheFloorIsDroppedNotStretched(t *testing.T) {
	fake := &fakePlanner{answer: `{"scenes":[{"index":1,"effects":[
		{"layer":"se","at_seconds":1,"duration_seconds":0.3,"prompt":"too short"},
		{"layer":"se","at_seconds":2,"duration_seconds":0,"prompt":"no length"},
		{"layer":"se","at_seconds":3,"duration_seconds":0.5,"prompt":"exactly the floor"}]}]}`}

	plan, err := audiodirector.NewPlanner(fake).Plan(context.Background(), audiodirector.PlanInput{Scenes: []audiodirector.Scene{{Index: 1, Start: 0, End: 10, Clips: 4}}, Scope: domain.AudioScopeOf(domain.QualityBalanced)})

	require.NoError(t, err)
	require.Len(t, plan[1].Effects, 1)
	assert.Equal(t, "exactly the floor", plan[1].Effects[0].Prompt)
	assert.InDelta(t, audiodirector.MinEffectSeconds, plan[1].Effects[0].Seconds, 1e-9)
}
