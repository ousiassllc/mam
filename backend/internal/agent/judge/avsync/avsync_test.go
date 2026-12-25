package avsync_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/judge"
	"github.com/ousiassllc/mam/backend/internal/agent/judge/avsync"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/avmetric"
	"github.com/ousiassllc/mam/backend/internal/media"
)

type tools struct {
	hasAudio             bool
	probeErr, extractErr error
}

func (t tools) Probe(context.Context, string) (media.Info, error) {
	return media.Info{Duration: 4, FPS: 24, HasAudio: t.hasAudio}, t.probeErr
}

func (t tools) MeasureLoudness(context.Context, string, float64) (media.Loudness, error) {
	return media.Loudness{Integrated: -18}, nil
}

func (t tools) ExtractAudio(_ context.Context, _, dst string, _ float64) error {
	if t.extractErr != nil {
		return t.extractErr
	}
	return os.WriteFile(dst, []byte("wav"), 0o600)
}

type model struct {
	answer string
	got    llm.Request
}

func (m *model) Complete(_ context.Context, _ llm.Agent, req llm.Request) (llm.Response, error) {
	m.got = req
	return llm.Response{Text: m.answer}, nil
}

type frames struct{}

func (frames) Sample(context.Context, string, judge.SampleSpec) (judge.Clip, error) {
	return judge.Clip{Duration: 4, FPS: 24, Frames: []judge.Frame{{JPEG: []byte("f")}}}, nil
}

// answer claims to have heard the Take and reports a problem of the sound.
const answer = `{"result":"pass","overall_confidence":0.9,
"issues":[{"type":"narration_mismatch","severity":"high","dimension":"audio_content","description":"wrong line"}],
"audio":{"heard":%HEARD%,"transcript":"hello"}}`

func evaluate(t *testing.T, on bool, tl avsync.Tools, heard string) (domain.JudgeResult, llm.Request) {
	t.Helper()
	source := avsync.Source(func(context.Context, string) bool { return on }, tl, slog.New(slog.DiscardHandler))
	m := &model{answer: strings.Replace(answer, "%HEARD%", heard, 1)}
	res, err := judge.New(m, frames{}, nil, judge.DefaultConfig(), nil).Evaluate(context.Background(), judge.Input{
		VideoPath: "take.mp4",
		Sound:     source(context.Background(), "p", []byte(`{"storyboard":{"dialogue":"こんにちは"}}`), "take.mp4"),
	})
	require.NoError(t, err)
	return res, m.got
}

func TestJudge_HearsTheAudioTrackAndRecordsWhatItHeard(t *testing.T) {
	res, req := evaluate(t, true, tools{hasAudio: true}, "true")

	require.Len(t, req.Audio, 1)
	assert.Equal(t, "audio/wav", req.Audio[0].MimeType)
	assert.Contains(t, req.User, "こんにちは")
	require.NotNil(t, res.Metrics.Audio)
	assert.Equal(t, avmetric.Evaluated, res.Metrics.Audio.Status)
	assert.Equal(t, "hello", res.Metrics.Audio.Transcript)
	require.Len(t, res.Issues, 1)
	assert.Equal(t, avsync.DimAudioContent, res.Issues[0].Dimension)
	assert.Equal(t, domain.JudgeFail, res.Result)
}

func TestJudge_WithoutUsableSoundSaysWhyAndIgnoresWhatTheModelClaims(t *testing.T) {
	for name, tc := range map[string]struct {
		tools avsync.Tools
		heard string
		want  avmetric.Status
	}{
		"no audio track":         {tools{}, "true", avmetric.NoTrack},
		"unreadable video":       {tools{probeErr: errors.New("broken")}, "true", avmetric.Unreadable},
		"unreadable audio track": {tools{hasAudio: true, extractErr: errors.New("broken")}, "true", avmetric.Unreadable},
		"no ffmpeg":              {nil, "true", avmetric.Unreadable},
		"model did not hear it":  {tools{hasAudio: true}, "false", avmetric.NotHeard},
	} {
		t.Run(name, func(t *testing.T) {
			res, _ := evaluate(t, true, tc.tools, tc.heard)

			require.NotNil(t, res.Metrics.Audio)
			assert.Equal(t, tc.want, res.Metrics.Audio.Status)
			assert.Empty(t, res.Issues)
			assert.Equal(t, domain.JudgePass, res.Result)
		})
	}
}

func TestJudge_AudioEvaluationOffAsksNothingAboutSound(t *testing.T) {
	res, req := evaluate(t, false, tools{hasAudio: true}, "true")

	assert.Empty(t, req.Audio)
	assert.NotContains(t, req.User, "AUDIO")
	assert.Nil(t, res.Metrics.Audio)
	require.Len(t, res.Issues, 1)
	assert.Empty(t, res.Issues[0].Dimension, "a dimension that was not asked about is dropped as before")
}
