package sfx

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/domain"

	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/hearing"
)

// Placed is a generated effect: the clip to place and the silence its file starts with.
type Placed struct {
	Clip domain.AudioClip
	Lead float64
}

// Place puts the effect of each cue on the timeline. make is called once per Prompt: one sound is generated once and
// played at every cue that asks for it; it returns nil for a sound that could not be made.
func Place(cues []Cue, make func(Cue) (*Placed, error)) ([]domain.AudioClip, error) {
	made := map[string]*Placed{}
	var out []domain.AudioClip
	for _, cue := range cues {
		p, ok := made[cue.Prompt]
		if !ok {
			var err error
			if p, err = make(cue); err != nil {
				return out, err
			}
			made[cue.Prompt] = p
		}
		if p != nil {
			c := p.Clip
			c.StartSeconds = max(cue.At-p.Lead, 0)
			out = append(out, c)
		}
	}
	return out, nil
}

// Level reads how to place the generated effect at path, which is to sound for seconds: the silence its file starts
// with (it is started that much earlier), how long it then plays and its gain under speech peaking at speech dBFS.
func Level(ctx context.Context, t media.Tools, path string, seconds, speech float64) (lead, length, gainDB float64, err error) {
	file, err := t.AudioDuration(ctx, path)
	if err != nil {
		return 0, 0, 0, err
	}
	peak, err := hearing.PeakDB(ctx, t, path, file)
	if err != nil {
		return 0, 0, 0, err
	}
	lead, _, err = hearing.SpeechBounds(ctx, t, path, file)
	if err != nil {
		return 0, 0, 0, err
	}
	return lead, min(file, lead+seconds), GainDB(peak, speech), nil
}

// SpeechPeak is the loudest peak of the spoken lines in dBFS (0 when there is none). A line that cannot be measured
// (a silent one) sets no ceiling.
func SpeechPeak(ctx context.Context, t media.Tools, paths []string) float64 {
	loudest := 0.0
	for _, p := range paths {
		seconds, err := t.AudioDuration(ctx, p)
		if err != nil {
			continue
		}
		if peak, err := hearing.PeakDB(ctx, t, p, seconds); err == nil && (loudest == 0 || peak > loudest) {
			loudest = peak
		}
	}
	return loudest
}
