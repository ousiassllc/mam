package soundsync_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
	"github.com/ousiassllc/mam/backend/internal/service/soundsync"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

type store struct {
	base  string
	saved domain.EditTimeline
}

func (s *store) SaveEditTimeline(_ context.Context, _, _, baseID string, tl domain.EditTimeline) (domain.EditTimelineVersion, error) {
	s.base, s.saved = baseID, tl
	return domain.EditTimelineVersion{ID: "v2", Timeline: tl}, nil
}

// fixture is two 3 s clips of a 5 s Take, and a narration line that starts 0.3 s into its file, placed at 3.1 s.
func fixture(t *testing.T, shots map[string]editor.ShotFacts) (soundsync.Source, []domain.AudioClip) {
	t.Helper()
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	dir := t.TempDir()
	take := filepath.Join(dir, "take.mp4")
	require.NoError(t, os.WriteFile(take, testenv.PatternVideo(t, "160x284", 5), 0o600))
	require.NoError(t, tools.Synthesize(context.Background(), "aevalsrc='0.5*sin(2*PI*440*t)*gt(t,0.3)':s=48000:d=1.5", 1.5, filepath.Join(dir, "line.wav")))
	clip := func(shot string) domain.EditClip {
		return domain.EditClip{ShotID: shot, TakeID: shot, SourceSeconds: 5, Out: 3, Transition: domain.Transition{Type: editfx.TransitionCut}}
	}
	src := soundsync.Source{
		Version: domain.EditTimelineVersion{ID: "v1", ProjectID: "p", Timeline: domain.EditTimeline{Clips: []domain.EditClip{clip("a"), clip("b")}}},
		Shots:   shots, Tools: tools, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Path: func(rel string) string { return filepath.Join(dir, rel) },
		Cuts: func(_ context.Context, tl domain.EditTimeline) ([]media.Cut, error) {
			cuts := make([]media.Cut, len(tl.Clips))
			for i := range tl.Clips {
				cuts[i] = editplace.MediaCut(tl, i, take)
			}
			return cuts, nil
		},
		Clips: func(context.Context, domain.EditTimeline) ([]audiodirector.VideoClip, error) { return nil, nil },
	}
	line := domain.AudioClip{VoiceLine: domain.VoiceLine{Kind: domain.VoiceNarration, Text: "朝です"}, Layer: domain.LayerNarration, Path: "line.wav", StartSeconds: 3.1, DurationSeconds: 1.5}
	return src, []domain.AudioClip{line}
}

func TestSync_MovesTheCutToTheNarrationAndSavesItAsTheVersionOfTheAudio(t *testing.T) {
	src, made := fixture(t, map[string]editor.ShotFacts{})
	var in audiodirector.Input
	sync := soundsync.Prepare(&in, src)
	defer sync.Close()

	arranged, err := in.Arrange(context.Background(), made)

	require.NoError(t, err)
	require.NotNil(t, arranged)
	info, err := src.Tools.Probe(context.Background(), arranged.Rough)
	require.NoError(t, err)
	assert.InDelta(t, 6.0, info.Duration, 0.1, "the moved cut keeps its length")

	st, audio := &store{}, domain.AudioTimeline{EditTimelineID: "v1"}
	notes, err := sync.Save(context.Background(), st, &audio)
	require.NoError(t, err)
	assert.Len(t, notes, 1)
	assert.Equal(t, "v1", st.base)
	assert.Equal(t, "v2", audio.EditTimelineID)
	assert.InDelta(t, 3.4, st.saved.Starts()[1], 0.03, "the cut point is where the speech of the line starts")
}

func TestSync_HearsTheTempoInTheWholeMusicFileOfAShortScene(t *testing.T) {
	src, _ := fixture(t, map[string]editor.ShotFacts{})
	// Clicks at 0.1 s and every 0.5 s after: the 3.4 s the file plays are too short to hear a tempo in.
	require.NoError(t, src.Tools.Synthesize(context.Background(), "aevalsrc='0.8*sin(2*PI*1000*t)*lt(mod(t+0.4,0.5),0.03)':s=48000:d=10", 10, src.Path("bgm.wav")))
	bgm := domain.AudioClip{Layer: domain.LayerBGM, Path: "bgm.wav", DurationSeconds: 3.4}
	var in audiodirector.Input
	sync := soundsync.Prepare(&in, src)
	defer sync.Close()

	arranged, err := in.Arrange(context.Background(), []domain.AudioClip{bgm})

	require.NoError(t, err)
	require.NotNil(t, arranged)
	st := &store{}
	_, err = sync.Save(context.Background(), st, &domain.AudioTimeline{})
	require.NoError(t, err)
	assert.InDelta(t, 3.1, st.saved.Starts()[1], 0.03)
}

func TestSync_AFixedCutOrNoNarrationStaysAsItIs(t *testing.T) {
	for name, shots := range map[string]map[string]editor.ShotFacts{"fixed": {"b": {EditingFixed: true}}, "no narration": {}} {
		src, made := fixture(t, shots)
		if name == "no narration" {
			made = nil
		}
		var in audiodirector.Input
		sync := soundsync.Prepare(&in, src)

		arranged, err := in.Arrange(context.Background(), made)
		require.NoError(t, err, name)
		assert.Nil(t, arranged, name)

		st, audio := &store{}, domain.AudioTimeline{EditTimelineID: "v1"}
		notes, err := sync.Save(context.Background(), st, &audio)
		require.NoError(t, err, name)
		assert.Empty(t, notes, name)
		assert.Empty(t, st.base, "no version is added: %s", name)
		assert.Equal(t, "v1", audio.EditTimelineID, name)
		sync.Close()
	}
}
