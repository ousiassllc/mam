// Package visual is the part of the Editor Judge and the Editor Agent that looks at the direction of the picture: clips that
// barely move, black bars baked into a Take and telops that all just appear. What the Judge finds here, Apply settles.
package visual

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

const (
	// StillMotion is the mean YDIF under which a picture is nearly still: a little above the 0.66 that the slideshow-like
	// cut of 03 NEMUVA measured.
	StillMotion = 0.8
	// MinStillSeconds is the shortest clip whose stillness is noticed.
	MinStillSeconds = 1.5
	// minimalPreset is the Style Preset that asks for still pictures and plain telops.
	minimalPreset = "minimal"
	// barSlack is how far a Crop may reach into a bar and still take it away.
	barSlack = 0.005
)

// viewpoints tells the model of the Editor Judge what is looked at here.
const viewpoints = `
演出の観点も見てください: 画面内の動きの少なさ（画面の動き(YDIF) は 0〜255 で、0.8 未満はほぼ静止。静止に近いクリップが Motion なしで続くとスライドショーに見えます）、黒帯（素材に焼き込まれた帯）、テロップの演出の単調さ（登場アニメーションが 1 つも無い。PR 表記は除く）。
これらは Motion の追加・黒帯の切り抜き（余白はぼかし背景）・fade の登場アニメーションで直せます。各クリップの値が書かれていない項目、Motion のあるクリップ、切り抜き済みの黒帯は指摘しないでください。`

// Direction is what the checks need besides the timeline. The zero value is a Project without a Style Preset: nothing of
// the direction of the picture is judged, told to the model or changed.
type Direction struct {
	// Preset is the Style Preset the setting of the Project stands for now ("" for none).
	Preset string
	// Measures holds what was measured on the Take of each clip, by Shot ID; empty when nothing was measured.
	Measures map[string]editfx.Measure
}

// Prompt is what is added to the instructions of the model of the Editor Judge.
func (d Direction) Prompt() string {
	if d.Preset == "" {
		return ""
	}
	return viewpoints
}

// Clips is what the checks look at: the timeline, the Direction and the Shots whose Editing the user fixed.
type Clips struct {
	Timeline domain.EditTimeline
	Direction
	Fixed func(shotID string) bool
	// Required are the required texts of the Brief.
	Required []textel.Required
}

// Of is the Clips of a timeline whose Shots are described by shots.
func Of[S interface{ Fixed() bool }](tl domain.EditTimeline, d Direction, shots map[string]S, required []textel.Required) Clips {
	return Clips{Timeline: tl, Direction: d, Required: required, Fixed: func(id string) bool {
		s, ok := shots[id]
		return ok && s.Fixed()
	}}
}

// stillness is the measured motion of clip i, when its stillness is for the Judge to tell.
func (in Clips) stillness(i int) (float64, bool) {
	c := in.Timeline.Clips[i]
	m, ok := in.Measures[c.ShotID]
	return m.Motion, ok && in.Preset != minimalPreset && !in.Fixed(c.ShotID) && !c.Manual.Motion && !c.EndCard
}

// still tells whether clip i is a nearly still picture that no Motion moves.
func (in Clips) still(i int) (float64, bool) {
	c := in.Timeline.Clips[i]
	v, ok := in.stillness(i)
	return v, ok && v < StillMotion && c.Motion == (editfx.Motion{}) && c.Length() >= MinStillSeconds
}

// bars is the measured picture inside the black bars of clip i, when its layout is for the Judge to tell; zero for none.
func (in Clips) bars(i int) editfx.Crop {
	c := in.Timeline.Clips[i]
	bars := in.Measures[c.ShotID].Bars
	if _, ok := bars.Normalize(); !ok || in.Fixed(c.ShotID) || c.Manual.Layout {
		return editfx.Crop{}
	}
	return bars
}

// barred tells whether the Crop of clip i leaves black bars in the picture.
func (in Clips) barred(i int) bool {
	bars, c := in.bars(i), in.Timeline.Clips[i].Crop
	if bars == (editfx.Crop{}) {
		return false
	}
	return c == (editfx.Crop{}) || c.X < bars.X-barSlack || c.Y < bars.Y-barSlack ||
		c.X+c.W > bars.X+bars.W+barSlack || c.Y+c.H > bars.Y+bars.H+barSlack
}

func animated(a textel.Animation) bool { return a != "" && a != textel.AnimationNone }

// flat tells what would animate the telops of a cut where none has an entrance: the text elements (elements) and the
// captions (captions; the animation of the captions is the whole timeline's, so not when one of them is the user's).
// The PR mark is not counted: it is there from the first frame.
func (in Clips) flat() (elements, captions bool) {
	if in.Preset == minimalPreset {
		return false, false
	}
	locked := false
	for _, c := range in.Timeline.Clips {
		mine := in.Fixed(c.ShotID) || c.Manual.Texts
		if c.Caption != "" {
			if in.Timeline.Style.CaptionAnimation != "" {
				return false, false
			}
			locked = locked || mine || in.Timeline.Style.ManualCaptionAnimation
			captions = captions || !mine
		}
		for _, e := range c.Texts {
			if e.Role == textel.RolePR {
				continue
			}
			if animated(e.Animation) {
				return false, false
			}
			elements = elements || !mine
		}
	}
	return elements, captions && !locked
}

// Findings are the checks of the direction of the picture.
func Findings(in Clips) []domain.EditorFinding {
	if in.Preset == "" {
		return nil
	}
	var out []domain.EditorFinding
	for i, c := range in.Timeline.Clips {
		if v, ok := in.still(i); ok {
			out = append(out, domain.EditorFinding{
				ClipIndex: i + 1,
				Issue:     fmt.Sprintf("クリップ %d は %.1f 秒のあいだ画面がほぼ静止しています（動きの量 %.2f）", i+1, c.Length(), v),
				Action:    fmt.Sprintf("クリップ %d に Motion（push_in / pull_out）を足す", i+1),
			})
		}
		if in.barred(i) {
			out = append(out, domain.EditorFinding{
				ClipIndex: i + 1,
				Issue:     fmt.Sprintf("クリップ %d の映像に黒帯があります", i+1),
				Action:    fmt.Sprintf("クリップ %d の黒帯を切り抜き、余白はぼかし背景にする", i+1),
			})
		}
		if in.plain(i) {
			out = append(out, domain.EditorFinding{
				ClipIndex: i + 1,
				Issue:     fmt.Sprintf("クリップ %d の価格・CTA・商品名が本文と同じ見た目で、役割による差がありません", i+1),
				Action:    fmt.Sprintf("クリップ %d のテロップに役割を付ける", i+1),
			})
		}
	}
	if elements, captions := in.flat(); elements || captions {
		out = append(out, domain.EditorFinding{
			Issue:  "テロップがどれも登場アニメーションなしで、演出が単調です",
			Action: "テロップに fade の登場アニメーションを付ける",
		})
	}
	return out
}

// Apply settles what Findings tells, changing the clips and the style of in.Timeline into tl, and returns a note for each
// change. Motions alternate between a push in and a pull out, clip by clip.
func Apply(in Clips) (tl domain.EditTimeline, notes []string) {
	tl = domain.EditTimeline{Clips: slices.Clone(in.Timeline.Clips), Style: in.Timeline.Style}
	if in.Preset == "" {
		return tl, nil
	}
	elements, captions := in.flat()
	for i := range tl.Clips {
		c := &tl.Clips[i]
		if _, ok := in.still(i); ok {
			kind := editfx.MotionPushIn
			if i%2 == 1 {
				kind = editfx.MotionPullOut
			}
			c.Motion = editfx.Motion{Type: kind, Amount: editfx.DefaultMotionAmount, Easing: editfx.EasingSmooth}
			notes = append(notes, fmt.Sprintf("クリップ %d に Motion を追加", i+1))
		}
		if in.barred(i) {
			c.Crop = in.bars(i)
			notes = append(notes, fmt.Sprintf("クリップ %d の黒帯を切り抜き", i+1))
		}
		if in.plain(i) {
			c.Caption, c.Texts = in.dressRoles(i)
			notes = append(notes, fmt.Sprintf("クリップ %d のテロップに役割を付けた", i+1))
		}
		if elements && !in.Fixed(c.ShotID) && !c.Manual.Texts {
			c.Texts = slices.Clone(c.Texts)
			for k := range c.Texts {
				if c.Texts[k].Role != textel.RolePR {
					c.Texts[k].Animation = textel.AnimationFade
				}
			}
		}
	}
	if captions {
		tl.Style.CaptionAnimation = string(textel.AnimationFade)
	}
	if elements || captions {
		notes = append(notes, "テロップに fade の登場アニメーションを追加")
	}
	return tl, notes
}

// Describe is what the model of the Editor Judge is told of clip i besides what the timeline says: only what it may report.
func Describe(in Clips, i int) string {
	if in.Preset == "" {
		return ""
	}
	var sb strings.Builder
	if v, ok := in.stillness(i); ok {
		fmt.Fprintf(&sb, " / 画面の動き(YDIF): %.2f", v)
	}
	if in.bars(i) != (editfx.Crop{}) {
		if in.barred(i) {
			sb.WriteString(" / 黒帯: あり")
		} else {
			sb.WriteString(" / 黒帯: 切り抜き済み")
		}
	}
	c := in.Timeline.Clips[i]
	if (c.Caption != "" || len(c.Texts) > 0) && in.Preset != minimalPreset && !in.Fixed(c.ShotID) && !c.Manual.Texts {
		entrance := "なし"
		if c.Caption != "" && in.Timeline.Style.CaptionAnimation != "" || slices.ContainsFunc(c.Texts, func(e textel.Element) bool { return e.Role != textel.RolePR && animated(e.Animation) }) {
			entrance = "あり"
		}
		sb.WriteString(" / テロップの登場アニメーション: " + entrance)
	}
	return sb.String()
}
