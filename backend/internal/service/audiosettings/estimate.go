package audiosettings

import (
	"context"
	"errors"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/localvoice"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service/localspeech"
)

// Video is what is known of a video before its Audio Production.
type Video struct {
	Quality domain.QualityPolicy
	// Lines are the Dialogue / Narration entries of the script.
	Lines   []string
	Scenes  int
	Seconds float64
}

// Estimator approximates what the Audio Production of a Project's video would be billed by the paid vendors, with the saved
// providers (after the fallback to the cloud) and the stored API keys: 0 when everything runs on this PC or nothing can be called.
// It is an approximation: every sound layer of the Quality Policy is priced at the length of the video. Nil without a speech vendor,
// as no audio is produced then.
func (s *Service) Estimator(p audiodirector.Providers, voices localspeech.Lookup) func(context.Context, string, Video) (float64, error) {
	if p.Speech == nil {
		return nil
	}
	return func(ctx context.Context, projectID string, v Video) (float64, error) {
		return s.estimate(ctx, p, voices, projectID, v)
	}
}

func (s *Service) estimate(ctx context.Context, p audiodirector.Providers, voices localspeech.Lookup, projectID string, v Video) (float64, error) {
	opts, err := s.Load()
	if errors.Is(err, ErrUnreadable) {
		opts = Defaults() // a run is refused until the file is fixed, and may be made with the cloud afterwards
	} else if err != nil {
		return 0, err
	}
	scope := domain.AudioScopeOf(v.Quality)
	in := audiodirector.Input{
		ProjectID: projectID, Scenes: []audiodirector.Scene{{Lines: v.Lines}},
		VoiceProvider: opts.VoiceProvider, LipSyncProvider: opts.LipSyncProvider,
	}
	if scope.LipSync {
		in.Clips = []audiodirector.VideoClip{{}}
	}
	var noKey *localvoice.NoCloudKeyError
	if _, err := s.Settle(ctx, &in, voices, "", opts.FallbackToCloud); errors.As(err, &noKey) {
		return 0, nil // the run is refused before anything is paid
	} else if err != nil {
		return 0, err
	}
	prices := audiodirector.DefaultPrices()
	var usd float64
	if !in.VoiceProvider.IsLocal() {
		keyID, price := localvoice.RoleVoice.CloudKeyID(), prices.TTS
		if r, ok := p.Relays[in.VoiceProvider]; ok {
			keyID, price = string(in.VoiceProvider), r.Price
		}
		var speech float64
		for _, entry := range v.Lines {
			if line, ok := domain.ParseVoiceLine(entry); ok {
				speech += price(line.Text)
			}
		}
		if speech > 0 {
			ok, err := s.configured(keyID)
			if err != nil || !ok {
				return 0, err // without the voice's key the run is refused before anything is paid
			}
			usd += speech
		}
	}
	sound, err := s.soundCost(p, scope, in.LipSyncProvider, v)
	return usd + sound, err
}

// soundCost is the part of the estimate that the lines do not bear on: music, sound effects and Lip Sync.
func (s *Service) soundCost(p audiodirector.Providers, scope domain.AudioScope, lipSync localvoice.LipSyncProvider, v Video) (float64, error) {
	prices := audiodirector.DefaultPrices()
	var usd float64
	elevenLabs, err := s.configured(localvoice.RoleVoice.CloudKeyID())
	if err != nil {
		return 0, err
	}
	if elevenLabs && p.Music != nil && scope.Has(domain.LayerBGM) {
		scenes := float64(max(v.Scenes, 1))
		usd += prices.Music(scenes * min(max(v.Seconds/scenes, audiodirector.MinMusicSeconds), audiodirector.MaxMusicSeconds))
	}
	if elevenLabs && p.Sounds != nil {
		for _, layer := range []domain.AudioLayer{domain.LayerAmbience, domain.LayerSE, domain.LayerFoley} {
			if scope.Has(layer) {
				usd += prices.SFX(v.Seconds)
			}
		}
	}
	if scope.LipSync && lipSync != localvoice.LipSyncLocal && p.LipSync != nil {
		ok, err := s.configured(localvoice.RoleLipSync.CloudKeyID())
		if err != nil {
			return 0, err
		}
		if ok {
			usd += prices.LipSync(scope.LipSyncModel, v.Seconds)
		}
	}
	return usd, nil
}
