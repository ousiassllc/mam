package audiodirector

import (
	"context"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/localvoice"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// speaker is who speaks the lines of one run, the model its lines are recorded under in the ledger and on the clip, and what
// a line costs (the local voice costs nothing to call, and is still recorded).
type speaker struct {
	model domain.ModelName
	price func(text string) float64
	say   func(ctx context.Context, line domain.VoiceLine) (Speech, error)
}

// speakerFor chooses who speaks the lines of the run and makes sure they can be spoken before anything is paid for: for ElevenLabs a stored
// API key; for a local voice a usable reference voice for every speaker (never another voice for one without) and a server that runs.
func (d *Director) speakerFor(ctx context.Context, in Input, lines []domain.VoiceLine) (speaker, error) {
	cloud, price, voice := d.Providers.Speech, d.Prices.TTS, in.VoiceProvider
	if r, ok := d.Providers.Relays[voice]; ok {
		cloud, price, voice = r, r.Price, ""
	}
	switch voice {
	case "", localvoice.ElevenLabs:
		if len(lines) > 0 && cloud == nil {
			return speaker{}, ErrNoAPIKey
		}
		// A missing key is known without a call: it is refused before the Planner's paid model call.
		if kc, ok := cloud.(KeyChecker); ok && len(lines) > 0 {
			if err := kc.CheckKey(); err != nil {
				return speaker{}, err
			}
		}
		return speaker{domain.ModelElevenLabsTTS, price, func(ctx context.Context, l domain.VoiceLine) (Speech, error) {
			return cloud.Synthesize(ctx, l)
		}}, nil
	case localvoice.Local, localvoice.Irodori:
		local := map[localvoice.Provider]LocalSynthesizer{localvoice.Local: d.Providers.LocalSpeech, localvoice.Irodori: d.Providers.LocalIrodori}[in.VoiceProvider]
		if err := localvoice.CheckFor(in.VoiceProvider.Vendor(), lines, in.LocalVoices, local != nil, func() error { return localvoice.Prepare(ctx, local, in.LocalVoices) }); err != nil {
			return speaker{}, err
		}
		return speaker{in.VoiceProvider.Model(), func(string) float64 { return 0 }, func(ctx context.Context, l domain.VoiceLine) (Speech, error) {
			return local.Synthesize(ctx, l, in.LocalVoices[localvoice.SpeakerOf(l)])
		}}, nil
	}
	return speaker{}, fmt.Errorf("%w: %q", localvoice.ErrUnknownProvider, in.VoiceProvider)
}
