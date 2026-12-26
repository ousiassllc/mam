// Package sfx decides where the automatic sound effects of a cut go: a whoosh into each transition and a pop where
// a telop, a price or a call to action appears.
package sfx

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// The placement.
const (
	// Lead is how long before a transition its whoosh starts (about three frames).
	Lead = 0.12
	// minGap is the closest two of the same sound come.
	minGap = 0.25
	// MaxCues bounds the effects of one video.
	MaxCues = 40

	// PeakDB is how loud an effect may peak in the mix; under speech it also stays belowSpeechDB under its peak.
	PeakDB        = -12.0
	belowSpeechDB = 9.0

	whooshSeconds = 0.8
	popSeconds    = 0.5
)

// Cue is one sound effect: Prompt is what it is generated from (cues with the same Prompt play the same sound), At
// the second of the video it sounds at and Seconds how long it is.
type Cue struct {
	Prompt      string
	At, Seconds float64
}

// Prompts of the effects, by the sound-effect direction of the Style Preset.
const (
	Whoosh     = "a short, soft, clean whoosh for a video transition, no music, no voice"
	Pop        = "a single short, soft, clean pop as a caption appears, no music, no voice"
	RichWhoosh = "a short, bright, punchy whoosh for a video transition, no music, no voice"
	RichPop    = "a single short, bright, playful pop as a caption appears, no music, no voice"
)

// Cues are the sound effects of tl, in order. dialogue maps a Shot to the line it speaks: a caption that writes it is
// a subtitle, not a telop. A Style Preset without sound effects has none.
func Cues(tl domain.EditTimeline, dialogue map[string]string) []Cue {
	whoosh, pop := Whoosh, Pop
	if preset, ok := stylepreset.Named(stylepreset.Setting(tl.Style.Preset)); ok {
		switch preset.SoundEffects {
		case stylepreset.SoundEffectsNone:
			return nil
		case stylepreset.SoundEffectsRich:
			whoosh, pop = RichWhoosh, RichPop
		}
	}
	var out []Cue
	starts := tl.Starts()
	shown := map[string]bool{} // the texts still on screen at the end of the clip before
	for i, c := range tl.Clips {
		if tl.OverlapSeconds(i) > 0 {
			out = append(out, Cue{Prompt: whoosh, At: max(starts[i]-Lead, 0), Seconds: whooshSeconds})
		}
		stays := map[string]bool{}
		appear := func(text string, at float64, toEnd bool) {
			if !(at == 0 && shown[text]) {
				out = append(out, Cue{Prompt: pop, At: starts[i] + at, Seconds: popSeconds})
			}
			stays[text] = stays[text] || toEnd
		}
		if c.Caption != "" && !subtitle(c.Caption, dialogue[c.ShotID]) {
			appear(c.Caption, 0, true)
		}
		for _, e := range c.Texts {
			if e.Role != textel.RolePR { // the disclosure is not an accent
				appear(e.Text, e.Start, e.Duration == 0 || e.Start+e.Duration >= c.Length()-0.05)
			}
		}
		shown = stays
	}
	return thin(out)
}

// thin sorts the cues and drops those that would pile the same sound up.
func thin(cues []Cue) []Cue {
	slices.SortStableFunc(cues, func(a, b Cue) int { return cmp.Compare(a.At, b.At) })
	last := map[string]float64{}
	out := cues[:0]
	for _, c := range cues {
		if at, ok := last[c.Prompt]; (ok && math.Abs(c.At-at) < minGap) || len(out) >= MaxCues {
			continue
		}
		last[c.Prompt] = c.At
		out = append(out, c)
	}
	return out
}

// subtitle reports whether the caption writes the spoken line ("speaker: text"), possibly cut short.
func subtitle(caption, dialogue string) bool {
	line, ok := domain.ParseVoiceLine(dialogue)
	return ok && strings.HasPrefix(textel.CleanCaption(line.Text), strings.TrimSuffix(caption, "…"))
}

// noEffects matches a Brief that asks for no sound effects ("BGM・効果音なし", "効果音もBGMもなし", "SE不要", "no sound
// effects"). Only particles and "BGM" may come between the word and the refusal, so that "効果音あり・BGMなし" is not one;
// "SE" has to open its phrase, since "専任のSEは不要" is about an engineer.
var noEffects = regexp.MustCompile(`((効果音|サウンドエフェクト)|(^|[\s、。・,，（(/／:：]|BGM[と・、もや])(SE|SFX))` +
	`(\s*(・|と|も、|も|、|や|/|／)?\s*(BGM|音楽))?\s*(は|を|も|が|ともに|とも|の使用は|の使用を)?\s*[:：]?\s*(一切)?\s*` +
	`(なし|無し|は無|ありません|不要|必要ありません|必要ない|必要なし|いらない|要らない|いりません|使わ|使いません|使用しない|使用しません|入れない|入れず|入れません|つけない|つけません|付けない|付けません|禁止)` +
	`|(?i:\b(no|without)\s+(any\s+)?((background\s+)?(music|bgm)\s+(or|and|nor)\s+)?(sound[- ]?effects?|sfx)\b)|\b[Nn]o\s+SE\b`)

// Silenced reports whether the Brief asks for a video without sound effects.
func Silenced(b domain.Brief) bool {
	return noEffects.MatchString(strings.Join([]string{b.ContentType, b.Objective, b.Subject, b.Mood, b.Style, b.AdditionalInstruction}, "\n"))
}

// GainDB is the level of an effect whose file peaks at peak dBFS, under speech that peaks at speech dBFS (0 when
// there is none): the SE gain of the mix at most, and never so loud that it stands out of the narration.
func GainDB(peak, speech float64) float64 {
	ceiling := PeakDB
	if speech != 0 {
		ceiling = min(ceiling, speech-belowSpeechDB)
	}
	return math.Round(min(domain.LayerSE.MixGainDB(), ceiling-peak)*10) / 10
}
