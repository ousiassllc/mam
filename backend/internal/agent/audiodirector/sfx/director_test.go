package sfx_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/sfx"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

// These run the Audio Director with sound effect cues. They live here so that the line limit of package
// audiodirector (.linterly-baseline) does not grow.

// vendors speaks every line with a 0.5 full scale tone and makes every effect as a full scale one that starts after
// 0.2 s of silence.
type vendors struct {
	t     *testing.T
	tools media.Tools
	mu    sync.Mutex
	made  []string
}

func (v *vendors) wav(graph string, seconds float64) (audiodirector.Speech, error) {
	path := filepath.Join(v.t.TempDir(), "a.wav")
	if err := v.tools.Synthesize(context.Background(), graph, seconds, path); err != nil {
		return audiodirector.Speech{}, err
	}
	data, err := os.ReadFile(path)
	return audiodirector.Speech{Data: data, Ext: "wav"}, err
}

func (v *vendors) Synthesize(context.Context, domain.VoiceLine) (audiodirector.Speech, error) {
	return v.wav("aevalsrc='0.5*sin(2*PI*440*t)':s=48000:d=1", 1)
}

func (v *vendors) Generate(_ context.Context, prompt string, _ float64, _ bool) (audiodirector.Speech, error) {
	v.mu.Lock()
	v.made = append(v.made, prompt)
	v.mu.Unlock()
	return v.wav("aevalsrc='0.99*sin(2*PI*900*t)*gt(t,0.2)':s=48000:d=1", 1)
}

func produce(t *testing.T, quality domain.QualityPolicy, in audiodirector.Input) (domain.AudioTimeline, *vendors) {
	t.Helper()
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	v := &vendors{t: t, tools: tools}
	d := audiodirector.New(audiodirector.Deps{Providers: audiodirector.Providers{Speech: v, Sounds: v}, Tools: tools, Root: t.TempDir()})
	in.ProjectID, in.EditTimelineID, in.Quality, in.Seconds = "p", "e", quality, 6
	in.Scenes = []audiodirector.Scene{{Index: 1, Start: 0, End: 6, Clips: 2, Lines: []string{"ナレーション: 朝です"}}}
	tl, err := d.Produce(context.Background(), in)
	require.NoError(t, err)
	return tl, v
}

func effects(tl domain.AudioTimeline) []domain.AudioClip {
	var out []domain.AudioClip
	for _, c := range tl.Clips {
		if c.LayerOf() == domain.LayerSE {
			out = append(out, c)
		}
	}
	return out
}

var cues = []sfx.Cue{{Prompt: sfx.Whoosh, At: 2.88, Seconds: 0.8}, {Prompt: sfx.Pop, At: 3, Seconds: 0.5}, {Prompt: sfx.Whoosh, At: 4.88, Seconds: 0.8}}

func TestDirector_PlacesOneGeneratedSoundAtEveryCueUnderTheNarration(t *testing.T) {
	tl, v := produce(t, domain.QualityBalanced, audiodirector.Input{Cues: cues})

	assert.Equal(t, []string{sfx.Whoosh, sfx.Pop}, v.made, "each sound is generated once")
	got := effects(tl)
	require.Len(t, got, 3)
	assert.InDelta(t, 2.68, got[0].StartSeconds, 0.03, "started earlier by the silence the file starts with")
	assert.InDelta(t, 4.68, got[2].StartSeconds, 0.03)
	assert.Equal(t, got[0].Path, got[2].Path)
	assert.NotEqual(t, got[0].Path, got[1].Path, "the pop does not overwrite the file of the whoosh")
	// The line peaks at -6 dBFS and the effect at 0 dBFS: it is turned down to 9 dB under the line.
	assert.InDelta(t, -15.0, got[0].GainDB, 0.3)
	assert.NotEmpty(t, tl.MixPath)
}

func TestDirector_NoEffectsWhenTheBriefRefusesThemOrTheQualityPolicyDoesNotPayForThem(t *testing.T) {
	quiet, v := produce(t, domain.QualityMaxQuality, audiodirector.Input{Cues: cues, Brief: domain.Brief{AdditionalInstruction: "BGM・効果音なし"}})
	assert.Empty(t, effects(quiet))
	for _, p := range v.made {
		assert.NotContains(t, []string{sfx.Whoosh, sfx.Pop}, p)
	}
	var refused []domain.AudioLayer
	for _, s := range quiet.Skipped {
		if s.Reason == domain.SkipPolicy {
			refused = append(refused, s.Layer)
		}
	}
	assert.Subset(t, refused, []domain.AudioLayer{domain.LayerSE, domain.LayerFoley})

	fast, v := produce(t, domain.QualityFast, audiodirector.Input{Cues: cues})
	assert.Empty(t, effects(fast))
	assert.Empty(t, v.made)
}

func TestDirector_PlacesTheEffectsOfTheArrangedCut(t *testing.T) {
	var heard []domain.AudioClip
	tl, _ := produce(t, domain.QualityBalanced, audiodirector.Input{Cues: cues, Arrange: func(_ context.Context, made []domain.AudioClip) (*audiodirector.Arranged, error) {
		heard = append(heard, made...)
		return &audiodirector.Arranged{Cues: []sfx.Cue{{Prompt: sfx.Pop, At: 1.5, Seconds: 0.5}}}, nil
	}})

	require.NotEmpty(t, heard)
	assert.Equal(t, domain.LayerNarration, heard[0].LayerOf())
	got := effects(tl)
	require.Len(t, got, 1)
	assert.InDelta(t, 1.3, got[0].StartSeconds, 0.03)
}
