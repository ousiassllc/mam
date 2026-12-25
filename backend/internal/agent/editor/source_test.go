package editor_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

type recordingLLM struct{ user string }

func (f *recordingLLM) Complete(_ context.Context, _ llm.Agent, req llm.Request) (llm.Response, error) {
	f.user = req.User
	return llm.Response{Text: `{"verdict":"pass","findings":[]}`}, nil
}

// shortInput is two clips of 4 s for a 15 s Brief, from Takes of takeSeconds.
func shortInput(takeSeconds float64) editor.JudgeInput {
	in := judgeInput()
	in.Brief.Duration = "15秒"
	for i := range in.Timeline.Clips {
		in.Timeline.Clips[i].Out, in.Timeline.Clips[i].SourceSeconds = 4, takeSeconds
	}
	return in
}

func TestJudge_TellsTheModelTheSourceLengthOfEveryClip(t *testing.T) {
	f := &recordingLLM{}
	_, _, err := editor.NewJudge(f).Judge(context.Background(), shortInput(5.06))
	require.NoError(t, err)
	assert.Contains(t, f.user, "素材尺 5.1 秒（延ばせる残り: 前 0.0 秒・後ろ 1.1 秒）")
}

func TestJudge_AsksForAShotWhenTheTakesCannotReachTheBriefDuration(t *testing.T) {
	verdict, findings, err := editor.NewJudge(nil).Judge(context.Background(), shortInput(5.06))
	require.NoError(t, err)
	assert.Equal(t, domain.EditorNeedShot, verdict)
	require.Len(t, findings, 1)
	require.NotNil(t, findings[0].Need)
	assert.True(t, findings[0].Need.Valid(2))
	assert.InDelta(t, 7, findings[0].Need.DurationSeconds, 0.01)
}

func TestJudge_ReEditsWhenTheTakesStillHaveRoom(t *testing.T) {
	verdict, findings, err := editor.NewJudge(nil).Judge(context.Background(), shortInput(10))
	require.NoError(t, err)
	assert.Equal(t, domain.EditorReEdit, verdict)
	require.Len(t, findings, 1)
	assert.Nil(t, findings[0].Need)
}
