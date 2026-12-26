// Package stylepreset is the Style Presets (演出プリセット): the camera motion, transitions, text animations, look,
// overlay and sound-effect direction that are chosen together, and the choice of one from the Production Template and
// the Mood of the Brief.
package stylepreset

import (
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Setting is the Style Preset setting of a Project: Unspecified (edit as without presets), Auto, or a preset.
type Setting string

// Settings.
const (
	Unspecified Setting = ""
	Auto        Setting = "auto"
	Clean       Setting = "clean"
	Luxury      Setting = "luxury"
	Pop         Setting = "pop"
	Minimal     Setting = "minimal"
)

// Production Templates that change the choice (the values of domain.ProductionTemplate: domain's sub-packages do not
// import domain).
const (
	templateProductCM = "product_cm"
	templateDrama     = "drama"
	templateSNSShort  = "sns_short"
)

// Transition is the switch of one preset into a clip (domain.Transition converts from it).
type Transition struct {
	Type    editfx.TransitionType
	Seconds float64
}

// Settings lists every valid Setting in display order.
func Settings() []Setting { return []Setting{Unspecified, Auto, Clean, Luxury, Pop, Minimal} }

// Valid reports whether s is a known setting.
func (s Setting) Valid() bool { return slices.Contains(Settings(), s) }

// Label is the display name of the setting.
func (s Setting) Label() string {
	switch s {
	case Unspecified:
		return "指定なし"
	case Auto:
		return "自動"
	case Clean:
		return "クリーン（clean）"
	case Luxury:
		return "ラグジュアリー（luxury）"
	case Pop:
		return "ポップ（pop）"
	case Minimal:
		return "ミニマル（minimal）"
	}
	return string(s)
}

// Description says what the setting does.
func (s Setting) Description() string {
	switch s {
	case Unspecified:
		return "プリセットを使わず、従来どおりに編集します。"
	case Auto:
		return "Production Template と Brief の Mood から選びます。"
	case Clean:
		return "緩い寄り引き、短い dissolve、控えめなフェードのテロップ、薄いルックと少しのきらめき。清潔感・スキンケア向け。"
	case Luxury:
		return "ゆっくりした寄り、fade / hblur、温かいルックと周辺減光・弱いグロウ、光漏れ。高級感向け。"
	case Pop:
		return "大きめのモーション（パンを含む）、slide / zoom、弾むテロップ、明るいルックときらめき。"
	case Minimal:
		return "モーションなし、ハードカット、テロップの動き・ルック・オーバーレイなし。"
	}
	return ""
}

// SoundEffects is the sound-effect direction of a preset. It is data for the sound-effect work; editing does not use it.
type SoundEffects string

// Sound-effect directions.
const (
	SoundEffectsNone  SoundEffects = "none"
	SoundEffectsLight SoundEffects = "light"
	SoundEffectsRich  SoundEffects = "rich"
)

// Preset is one Style Preset.
type Preset struct {
	Name Setting
	// Motions are given to the clips in turn; empty: no motion.
	Motions []editfx.Motion
	// Transitions are given to the scene-change joints in turn.
	Transitions []Transition
	// Animation is how the captions and the text elements enter ("": at once).
	Animation    textel.Animation
	Look         editfx.Look
	Overlay      editfx.Overlay
	RichText     bool
	SoundEffects SoundEffects
}

func motion(t editfx.MotionType, amount float64) editfx.Motion {
	return editfx.Motion{Type: t, Amount: amount, Easing: editfx.EasingSmooth}
}

func transition(t editfx.TransitionType, seconds float64) Transition {
	return Transition{Type: t, Seconds: seconds}
}

// Named is the preset called name; false for Unspecified, Auto and unknown names. The strengths are mild: the colour of
// a product must not change noticeably.
func Named(name Setting) (Preset, bool) {
	switch name {
	case Clean:
		return Preset{
			Name:        Clean,
			Motions:     []editfx.Motion{motion(editfx.MotionPushIn, 0.08), motion(editfx.MotionPullOut, 0.08)},
			Transitions: []Transition{transition(editfx.TransitionDissolve, 0.25)},
			Animation:   textel.AnimationFade,
			Look:        editfx.Look{Color: 0.3},
			Overlay:     editfx.Overlay{Kind: editfx.OverlaySparkle, Intensity: 0.2},
			RichText:    true, SoundEffects: SoundEffectsLight,
		}, true
	case Luxury:
		return Preset{
			Name:        Luxury,
			Motions:     []editfx.Motion{motion(editfx.MotionPushIn, 0.08)},
			Transitions: []Transition{transition(editfx.TransitionFade, 0.4), transition(editfx.TransitionHBlur, 0.4)},
			Animation:   textel.AnimationFade,
			Look:        editfx.Look{Color: 0.4, Vignette: 0.3, Glow: 0.2, Tone: editfx.ToneWarm},
			Overlay:     editfx.Overlay{Kind: editfx.OverlayLightLeak, Intensity: 0.25},
			RichText:    true, SoundEffects: SoundEffectsLight,
		}, true
	case Pop:
		return Preset{
			Name: Pop,
			Motions: []editfx.Motion{motion(editfx.MotionPushIn, 0.15), motion(editfx.MotionPanLeft, 0.12),
				motion(editfx.MotionPullOut, 0.15), motion(editfx.MotionPanRight, 0.12)},
			Transitions: []Transition{transition(editfx.TransitionSlideLeft, 0.3), transition(editfx.TransitionZoomIn, 0.3)},
			Animation:   textel.AnimationPop,
			Look:        editfx.Look{Color: 0.45, Glow: 0.25},
			Overlay:     editfx.Overlay{Kind: editfx.OverlaySparkle, Intensity: 0.45},
			RichText:    true, SoundEffects: SoundEffectsRich,
		}, true
	case Minimal:
		return Preset{Name: Minimal, Transitions: []Transition{{Type: editfx.TransitionCut}}, SoundEffects: SoundEffectsNone}, true
	}
	return Preset{}, false
}

// moodWords are searched in this order: 「高級・ミニマル」 asks for luxury.
var moodWords = []struct {
	preset Setting
	words  []string
}{
	{Luxury, []string{"高級", "上質", "エレガント", "ラグジュアリー"}},
	{Pop, []string{"ポップ", "明るい", "元気"}},
	{Clean, []string{"ナチュラル", "清潔", "透明感", "温かい"}},
	{Minimal, []string{"ミニマル", "シンプル"}},
}

// auto picks the preset of a Production Template and a Mood: the Mood first, else the default of the template.
func auto(t, mood string) Setting {
	for _, m := range moodWords {
		if slices.ContainsFunc(m.words, func(w string) bool { return strings.Contains(mood, w) }) {
			return m.preset
		}
	}
	switch t {
	case templateSNSShort:
		return Pop
	case templateDrama:
		return Minimal
	}
	return Clean
}

// Resolve is the preset a setting stands for in a Project; false when the setting is unspecified.
func Resolve(s Setting, t, mood string) (Preset, bool) {
	if s == Auto {
		s = auto(t, mood)
	}
	return Named(s)
}

// MotionFor is the camera move of clip i.
func (p Preset) MotionFor(i int) editfx.Motion {
	if len(p.Motions) == 0 {
		return editfx.Motion{}
	}
	return p.Motions[i%len(p.Motions)]
}

// TextAnimation is how a text element of a role enters. The PR mark is a disclosure: it is there from the first frame.
func (p Preset) TextAnimation(r textel.Role) textel.Animation {
	switch {
	case r == textel.RolePR || p.Animation == "":
		return ""
	case p.Name == Pop && r == textel.RoleCTA:
		return textel.AnimationSlideUp
	}
	return p.Animation
}

// Style is the effects of a whole timeline the preset gives.
func (p Preset) Style() editfx.TimelineStyle {
	return editfx.TimelineStyle{Preset: string(p.Name), Look: p.Look, Overlay: p.Overlay, RichText: p.RichText, CaptionAnimation: string(p.Animation)}
}

// EndCard reports whether a Rough Cut of the template closes with an end card.
func (p Preset) EndCard(t string) bool {
	return p.Name != "" && (t == templateProductCM || t == templateSNSShort)
}
