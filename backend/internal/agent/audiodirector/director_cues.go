package audiodirector

import (
	"context"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/sfx"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// Arranged is the cut after it was set to the sound (Input.Arrange): its picture, its clips and where its sound
// effects go.
type Arranged struct {
	Rough    string
	HasSound bool
	Clips    []VideoClip
	Cues     []sfx.Cue
}

// toCut sets the cut to the lines and the music that are made, then places the sound effects on it.
func (r *run) toCut(ctx context.Context) error {
	if r.in.Arrange != nil {
		a, err := r.in.Arrange(ctx, r.tl.Clips)
		if err != nil {
			return err
		}
		if a != nil {
			r.in.Rough, r.in.HasSound, r.in.Clips, r.in.Cues = a.Rough, a.HasSound, a.Clips, a.Cues
		}
	}
	if !r.scope.Has(domain.LayerSE) || len(r.in.Cues) == 0 || sfx.Silenced(r.in.Brief) {
		return nil
	}
	var spoken []string
	for _, c := range r.tl.Clips {
		if l := c.LayerOf(); l == domain.LayerNarration || l == domain.LayerDialogue {
			spoken = append(spoken, r.abs(c.Path))
		}
	}
	speech := sfx.SpeechPeak(ctx, r.d.Tools, spoken)
	clips, err := sfx.Place(r.in.Cues, func(cue sfx.Cue) (*sfx.Placed, error) { return r.effect(ctx, cue, speech) })
	r.tl.Clips = append(r.tl.Clips, clips...)
	return err
}

// effect generates the sound of the cue (nil when it could not be) and levels it against the speech.
func (r *run) effect(ctx context.Context, cue sfx.Cue, speech float64) (*sfx.Placed, error) {
	r.cueSounds++
	// Its own file name: the clip is taken off the timeline again, so that the number of a layer file would repeat.
	j := job{file: fmt.Sprintf("cue-%02d", r.cueSounds), layer: domain.LayerSE, model: domain.ModelElevenLabsSFX, prompt: cue.Prompt, length: cue.Seconds, seconds: cue.Seconds, cost: r.d.Prices.SFX(cue.Seconds)}
	if sounds := r.d.Providers.Sounds; sounds != nil {
		j.call = func(ctx context.Context) (Speech, error) { return sounds.Generate(ctx, j.prompt, j.seconds, false) }
	}
	n := len(r.tl.Clips)
	if err := r.make(ctx, j); err != nil || len(r.tl.Clips) == n {
		return nil, err
	}
	p := &sfx.Placed{Clip: r.tl.Clips[n]}
	r.tl.Clips = r.tl.Clips[:n]
	var err error
	if p.Lead, p.Clip.DurationSeconds, p.Clip.GainDB, err = sfx.Level(ctx, r.d.Tools, r.abs(p.Clip.Path), cue.Seconds, speech); err != nil {
		r.skip(domain.LayerSE, cue.Prompt, domain.SkipError, err.Error())
		return nil, ctx.Err()
	}
	return p, nil
}
