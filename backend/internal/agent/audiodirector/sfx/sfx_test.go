package sfx_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/sfx"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// promo is three 3 s clips: a hard cut into the second, a fade into the third.
func promo() domain.EditTimeline {
	clip := func(shot string, texts ...textel.Element) domain.EditClip {
		return domain.EditClip{ShotID: shot, TakeID: shot, Out: 3, Texts: texts, Transition: domain.Transition{Type: editfx.TransitionCut}}
	}
	name := textel.Element{Role: textel.RoleProductName, Text: "NEMUVA"}
	pr := textel.Element{Role: textel.RolePR, Text: "PR"}
	tl := domain.EditTimeline{Clips: []domain.EditClip{
		clip("a", pr),
		clip("b", pr, name),
		clip("c", pr, name, textel.Element{Role: textel.RolePrice, Text: "1,280円", Start: 1}),
	}}
	tl.Clips[0].Caption = "朝のひとくち"
	tl.Clips[1].Caption = "おはよう"
	tl.Clips[2].Transition = domain.Transition{Type: editfx.TransitionFade, Seconds: 0.5}
	return tl
}

func TestCues_AWhooshBeforeEachTransitionAndAPopWhereATelopAppears(t *testing.T) {
	got := sfx.Cues(promo(), map[string]string{"b": "美咲: おはよう"})

	type at struct {
		prompt string
		at     float64
	}
	var cues []at
	for _, c := range got {
		cues = append(cues, at{c.Prompt, float64(int(c.At*100+0.5)) / 100})
	}
	assert.Equal(t, []at{
		{sfx.Pop, 0},       // the telop of the script
		{sfx.Pop, 3},       // the product name; the subtitle of the line and the PR mark make none
		{sfx.Whoosh, 5.38}, // just before the fade starts at 5.5 s
		{sfx.Pop, 6.5},     // the price; the name that stays on screen does not appear again
	}, cues)
}

func TestCues_FollowTheStylePreset(t *testing.T) {
	tl := promo()
	tl.Style.Preset = "minimal"
	assert.Empty(t, sfx.Cues(tl, nil), "a preset without sound effects")

	tl.Style.Preset = "pop"
	assert.Equal(t, sfx.RichPop, sfx.Cues(tl, nil)[0].Prompt)
}

func TestSilenced_ReadsABriefThatAsksForNoEffects(t *testing.T) {
	for text, want := range map[string]bool{
		"ナレーション＋テロップ構成（BGM・効果音なし）":             true,
		"制約: 効果音は使わない":                         true,
		"SEなし":                                 true,
		"効果音・BGMは一切無し":                         true,
		"No sound effects, please":             true,
		"no music or sfx":                      true,
		"no BGM, no SE":                        true,
		"without any sound effects":            true,
		"効果音は入れず、声だけで":                         true,
		"BGM・SEなし":                             true,
		"効果音もBGMもなし":                           true,
		"BGM・効果音ともになし":                         true,
		"BGMもSEもなし":                            true,
		"効果音は使いません":                            true,
		"効果音は入れません":                            true,
		"効果音はいらない":                             true,
		"効果音も、BGMも不要":                          true,
		"効果音は必要ありません":                          true,
		"BGMやSEなし":                             true,
		"No background music or sound effects": true,
		"効果音あり・BGMなし":                          false,
		"効果音を入れてナレーションなし":                      false,
		"SEはありでBGMなし":                          false,
		"専任のSEは不要で導入できる SaaS":                  false,
		"効果音を入れてほしい。BGMなし":                     false,
		"BGMなし、効果音あり":                          false,
		"SEA を感じる夏の CM":                        false,
		"":                                     false,
	} {
		assert.Equal(t, want, sfx.Silenced(domain.Brief{AdditionalInstruction: text}), "%q", text)
	}
}

func TestGainDB_KeepsAnEffectUnderTheNarration(t *testing.T) {
	assert.InDelta(t, -12.0, sfx.GainDB(0, -3), 1e-9, "a full scale effect peaks at -12 dBFS")
	assert.InDelta(t, -19.0, sfx.GainDB(0, -10), 1e-9, "and 9 dB under quiet speech")
	assert.InDelta(t, -8.0, sfx.GainDB(-30, 0), 1e-9, "a quiet file is never raised above the SE gain")
}
