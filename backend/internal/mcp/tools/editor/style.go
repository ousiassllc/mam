package editor

import (
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
)

// StyleOut is the effects of the whole timeline.
type StyleOut struct {
	Preset           string         `json:"preset,omitempty" jsonschema:"この版の Rough Cut が適用した演出プリセット（無しなら省略）"`
	Look             editfx.Look    `json:"look" jsonschema:"全クリップの映像に掛けるルック"`
	Overlay          editfx.Overlay `json:"overlay" jsonschema:"カット点と見せ場に重ねる光（kind が空なら無し）"`
	RichText         bool           `json:"rich_text" jsonschema:"テロップを画像（角丸バッジ・縁取り・影）で描く"`
	CaptionAnimation string         `json:"caption_animation" jsonschema:"字幕の登場: 空（即時）, fade, slide_up, pop"`
	ManualLook       bool           `json:"manual_look,omitempty" jsonschema:"ルックは手動指定（作り直しても残る）"`
	ManualOverlay    bool           `json:"manual_overlay,omitempty" jsonschema:"オーバーレイは手動指定（作り直しても残る）"`
}

func styleOut(s editfx.TimelineStyle) StyleOut {
	return StyleOut{
		Preset: s.Preset, Look: s.Look, Overlay: s.Overlay, RichText: s.RichText, CaptionAnimation: s.CaptionAnimation,
		ManualLook: s.ManualLook, ManualOverlay: s.ManualOverlay,
	}
}

// StyleIn is the effects of the whole timeline to save. An omitted field stays as in the edited version.
type StyleIn struct {
	Look             *editfx.Look    `json:"look,omitempty" jsonschema:"ルック。color / vignette / glow は 0〜1、tone は空・warm・cool。省略すると変えない（{} で無し）"`
	Overlay          *editfx.Overlay `json:"overlay,omitempty" jsonschema:"kind は none, light_leak, bokeh, sparkle。intensity は 0〜1（既定 0.3）。省略すると変えない"`
	RichText         *bool           `json:"rich_text,omitempty" jsonschema:"省略すると変えない"`
	CaptionAnimation *string         `json:"caption_animation,omitempty" jsonschema:"none, fade, slide_up, pop。省略すると変えない"`
}

func (s StyleIn) save() editplace.SaveStyle {
	return editplace.SaveStyle{Look: s.Look, Overlay: s.Overlay, RichText: s.RichText, CaptionAnimation: s.CaptionAnimation}
}
